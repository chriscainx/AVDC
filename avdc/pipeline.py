"""Headless scraping and media organization pipeline decoupled from UI."""

from __future__ import annotations

import os
import shutil
from dataclasses import dataclass, field
from pathlib import Path
from typing import Callable

from PIL import Image

from avdc.http_client import HttpClient
from avdc.image_ops import (
    apply_watermarks,
    crop_poster_from_thumb,
    fix_poster_aspect,
    is_valid_image,
)
from avdc.models import AppConfig, MovieMetadata
from avdc.paths import resolve_asset_path
from avdc.nfo import write_nfo_file
from avdc.number_parser import discover_movies, escape_path, parse_media_file
from avdc.scrapers.router import ScraperRouter

LogCallback = Callable[[str], None]
ProgressCallback = Callable[[int, int], None]
ItemCallback = Callable[["ProcessResult"], None]


@dataclass
class ProcessResult:
    filepath: Path
    number: str
    status: str  # "success", "not_found", "timeout", "error"
    message: str = ""
    metadata: MovieMetadata | None = None
    output_dir: Path | None = None
    thumb_path: Path | None = None
    poster_path: Path | None = None
    nfo_path: Path | None = None
    part: str = ""
    has_cn_sub: bool = False
    is_leak: bool = False
    extra: dict[str, str] = field(default_factory=dict)


class ScrapingPipeline:
    """Core AVDC workflow that runs identically from CLI, GUI, or automation."""

    def __init__(
        self,
        config: AppConfig,
        http_client: HttpClient | None = None,
        *,
        assets_dir: str | Path | None = None,
        on_log: LogCallback | None = None,
        on_progress: ProgressCallback | None = None,
        on_item_done: ItemCallback | None = None,
    ) -> None:
        self.config = config
        self._owns_client = http_client is None
        self.http = http_client or HttpClient.from_config(config)
        self.router = ScraperRouter(self.http, config)
        self.assets_dir = Path(assets_dir) if assets_dir is not None else resolve_asset_path("Img")
        self.on_log = on_log or (lambda msg: None)
        self.on_progress = on_progress or (lambda cur, total: None)
        self.on_item_done = on_item_done or (lambda res: None)

    def close(self) -> None:
        if self._owns_client:
            self.http.close()

    def __enter__(self) -> ScrapingPipeline:
        return self

    def __exit__(self, *args: object) -> None:
        self.close()

    def _log(self, message: str) -> None:
        self.on_log(message)

    def _move_to_failed(self, filepath: Path, failed_folder: Path) -> None:
        if not self.config.common.failed_file_move or self.config.common.soft_link:
            return
        if not filepath.exists():
            return
        failed_folder.mkdir(parents=True, exist_ok=True)
        dest = failed_folder / filepath.name
        if not dest.exists():
            shutil.move(str(filepath), str(dest))
            self._log(f"[-] Moved to failed folder: {filepath.name}")

    def _download_image(self, url: str, dest: Path) -> bool:
        if not url or not url.startswith("http"):
            return False
        if dest.exists() and is_valid_image(dest):
            return True
        retries = max(1, self.config.proxy.retry)
        for _ in range(retries):
            try:
                self.http.download_file(url, dest)
                if is_valid_image(dest):
                    return True
            except Exception:
                continue
        if dest.exists():
            dest.unlink(missing_ok=True)
        return False

    def _move_media_and_subtitles(
        self,
        filepath: Path,
        output_dir: Path,
        naming_rule: str,
        failed_folder: Path,
    ) -> bool:
        ext = filepath.suffix
        target = output_dir / f"{naming_rule}{ext}"
        if target.exists():
            self._log(f"[+] Movie already exists: {target.name}")
            if filepath.parent != output_dir:
                self._move_to_failed(filepath, failed_folder)
            return False

        if self.config.common.soft_link:
            os.symlink(filepath.resolve(), target)
            self._log(f"[+] Movie linked: {target.name}")
        else:
            shutil.move(str(filepath), str(target))
            self._log(f"[+] Movie moved: {target.name}")

        # Move matching external subtitles if present
        moved_sub = False
        stem = filepath.stem
        for sub_ext in self.config.media.subtitle_extensions:
            candidate = filepath.parent / f"{stem}{sub_ext}"
            if candidate.exists():
                sub_target = output_dir / f"{naming_rule}{sub_ext}"
                shutil.move(str(candidate), str(sub_target))
                self._log(f"[+] Subtitle moved: {sub_target.name}")
                moved_sub = True
        return moved_sub

    def _cleanup_empty_dirs(self, root_dir: Path) -> None:
        if not root_dir.exists():
            return
        for current, dirs, files in os.walk(root_dir, topdown=False):
            p = Path(current)
            if p == root_dir:
                continue
            try:
                if not any(p.iterdir()):
                    p.rmdir()
                    self._log(f"[+] Deleted empty folder: {p}")
            except OSError:
                pass

    def process_file(
        self,
        filepath: str | Path,
        *,
        media_root: str | Path | None = None,
        website: str | None = None,
        appoint_number: str = "",
        appoint_url: str = "",
    ) -> ProcessResult:
        p = Path(filepath)
        root = Path(media_root) if media_root else (
            Path(self.config.media.media_path) if self.config.media.media_path else p.parent
        )
        success_root = root / self.config.common.success_output_folder
        failed_root = root / self.config.common.failed_output_folder

        file_info = parse_media_file(p, self.config)
        number = appoint_number.strip() or file_info.number
        site = website or self.config.common.website

        self._log(f"[!] Processing [{p.name}] -> number [{number}] (site={site})")
        meta = self.router.scrape(number, website=site, appoint_url=appoint_url)

        if meta.website == "timeout":
            res = ProcessResult(filepath=p, number=number, status="timeout", message="Network timeout")
            self.on_item_done(res)
            return res

        if not meta.is_valid:
            self._log(f"[-] Metadata not found for {number}")
            self._move_to_failed(p, failed_root)
            res = ProcessResult(filepath=p, number=number, status="not_found", message="Not found")
            self.on_item_done(res)
            return res

        # Build output folder
        rel_folder = meta.render_template(self.config.name_rule.folder_name)
        rel_folder = escape_path(rel_folder, self.config.escape.literals)
        output_dir = success_root / rel_folder
        output_dir.mkdir(parents=True, exist_ok=True)

        # Build canonical file basename
        naming_rule = meta.render_template(self.config.name_rule.naming_file)
        if file_info.is_leak:
            naming_rule += "-流出"
        if file_info.part:
            naming_rule += file_info.part
        if file_info.has_cn_sub:
            naming_rule += "-C"

        thumb_path = output_dir / f"{naming_rule}-thumb.jpg"
        poster_path = output_dir / f"{naming_rule}-poster.jpg"
        fanart_path = output_dir / f"{naming_rule}-fanart.jpg"
        nfo_path: Path | None = None

        has_cn_sub = file_info.has_cn_sub
        is_uncensored = file_info.is_uncensored or meta.is_uncensored or meta.imagecut == 3

        if self.config.common.main_mode == 1:
            # 1. Download main cover (thumb)
            if meta.cover:
                if not self._download_image(meta.cover, thumb_path):
                    self._log(f"[-] Failed to download cover for {number}")
                    self._move_to_failed(p, failed_root)
                    res = ProcessResult(filepath=p, number=number, status="error", message="Cover download failed")
                    self.on_item_done(res)
                    return res

            # 2. Poster generation (official small cover or geometric crop — no Baidu API)
            if self.config.file_download.poster and thumb_path.exists():
                imagecut = meta.imagecut
                if imagecut == 3 and self.config.uncensored.uncensored_poster == 1:
                    imagecut = 0

                poster_ready = False
                if imagecut == 3 and meta.cover_small:
                    tmp_small = output_dir / "cover_small.tmp.jpg"
                    if self._download_image(meta.cover_small, tmp_small):
                        with Image.open(tmp_small) as sm:
                            w, h = sm.size
                            if w > 0 and 1.4 <= (h / w) <= 1.6:
                                sm.convert("RGB").save(poster_path, quality=95)
                                poster_ready = True
                        tmp_small.unlink(missing_ok=True)
                    if not poster_ready:
                        imagecut = 0

                if not poster_ready and not poster_path.exists():
                    crop_poster_from_thumb(thumb_path, poster_path, mode=1 if imagecut == 1 else 0)
                if poster_path.exists():
                    fix_poster_aspect(poster_path)

            # 3. Fanart copy
            if self.config.file_download.fanart and thumb_path.exists() and not fanart_path.exists():
                shutil.copy2(thumb_path, fanart_path)

            # 4. Optional delete thumb if user disabled keeping thumb
            if not self.config.file_download.thumb and thumb_path.exists():
                thumb_path.unlink(missing_ok=True)

            # 5. Move video & external subtitles
            if self._move_media_and_subtitles(p, output_dir, naming_rule, failed_root):
                has_cn_sub = True

            # 6. Write XML-safe NFO
            if self.config.file_download.nfo:
                nfo_path = write_nfo_file(
                    output_dir,
                    naming_rule,
                    meta,
                    naming_media_template=self.config.name_rule.naming_media,
                    has_cn_sub=has_cn_sub,
                    is_leak=file_info.is_leak,
                )
                self._log(f"[+] NFO written: {nfo_path.name}")

            # 7. Extrafanart
            if self.config.extrafanart.extrafanart_download and meta.extrafanart:
                extra_dir = output_dir / (self.config.extrafanart.extrafanart_folder or "extrafanart")
                extra_dir.mkdir(parents=True, exist_ok=True)
                for idx, extra_url in enumerate(meta.extrafanart, start=1):
                    self._download_image(extra_url, extra_dir / f"fanart{idx}.jpg")

            # 8. Watermarks
            if self.config.mark.thumb_mark and thumb_path.exists():
                apply_watermarks(
                    thumb_path,
                    self.config.mark,
                    has_cn_sub=has_cn_sub,
                    is_leak=file_info.is_leak,
                    is_uncensored=is_uncensored,
                    assets_dir=self.assets_dir,
                )
            if self.config.mark.poster_mark and poster_path.exists():
                apply_watermarks(
                    poster_path,
                    self.config.mark,
                    has_cn_sub=has_cn_sub,
                    is_leak=file_info.is_leak,
                    is_uncensored=is_uncensored,
                    assets_dir=self.assets_dir,
                )
        else:
            # Mode 2: organize only
            self._move_media_and_subtitles(p, output_dir, naming_rule, failed_root)

        res = ProcessResult(
            filepath=p,
            number=meta.number or number,
            status="success",
            metadata=meta,
            output_dir=output_dir,
            thumb_path=thumb_path if thumb_path.exists() else None,
            poster_path=poster_path if poster_path.exists() else None,
            nfo_path=nfo_path,
            part=file_info.part,
            has_cn_sub=has_cn_sub,
            is_leak=file_info.is_leak,
        )
        self.on_item_done(res)
        return res

    def process_directory(
        self,
        media_path: str | Path | None = None,
        *,
        website: str | None = None,
    ) -> list[ProcessResult]:
        root = Path(media_path or self.config.media.media_path or os.getcwd())
        movies = discover_movies(root, self.config.media.media_extensions, self.config.escape.folders)
        total = len(movies)
        self._log(f"[+] Found {total} movies in {root}")
        if total == 0:
            self.on_progress(1, 1)
            return []

        results: list[ProcessResult] = []
        for idx, movie in enumerate(movies, start=1):
            try:
                res = self.process_file(movie, media_root=root, website=website)
            except Exception as exc:
                self._log(f"[-] Unexpected error on {movie.name}: {exc}")
                self._move_to_failed(movie, root / self.config.common.failed_output_folder)
                res = ProcessResult(filepath=movie, number="", status="error", message=str(exc))
                self.on_item_done(res)
            results.append(res)
            self.on_progress(idx, total)
            if res.status == "timeout":
                break

        self._cleanup_empty_dirs(root)
        self._log("[+] Batch processing finished.")
        return results

    def flatten_movies(self, media_path: str | Path | None = None) -> list[Path]:
        """Move all discovered movies (and matching subtitles) into `<media_path>/Movie_moved`."""
        root = Path(media_path or self.config.media.media_path or os.getcwd())
        dest_dir = root / "Movie_moved"
        dest_dir.mkdir(parents=True, exist_ok=True)
        movies = discover_movies(root, self.config.media.media_extensions, self.config.escape.folders)
        moved: list[Path] = []
        for movie in movies:
            if dest_dir in movie.parents:
                continue
            target = dest_dir / movie.name
            shutil.move(str(movie), str(target))
            moved.append(target)
            for sub_ext in self.config.media.subtitle_extensions:
                sub = movie.parent / f"{movie.stem}{sub_ext}"
                if sub.exists():
                    shutil.move(str(sub), str(dest_dir / sub.name))
        return moved
