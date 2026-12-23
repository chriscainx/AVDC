"""Emby / Jellyfin actor avatar synchronization client."""

from __future__ import annotations

import base64
import re
import shutil
from pathlib import Path
from typing import Any

from avdc.http_client import HttpClient
from avdc.models import EmbyConfig

_MIME_BY_SUFFIX = {
    ".jpg": "image/jpeg",
    ".jpeg": "image/jpeg",
    ".png": "image/png",
    ".webp": "image/webp",
}


class EmbyClient:
    """Modernized Emby/Jellyfin client supporting HTTP/HTTPS and correct image MIME types."""

    def __init__(self, config: EmbyConfig, http_client: HttpClient) -> None:
        self.config = config
        self.http = http_client

    @property
    def base_url(self) -> str:
        raw = self.config.emby_url.strip().replace("：", ":").rstrip("/")
        if not raw:
            return ""
        if not raw.startswith(("http://", "https://")):
            raw = "http://" + raw
        return raw

    def _auth_headers(self, extra: dict[str, str] | None = None) -> dict[str, str]:
        headers = {"X-Emby-Token": self.config.api_key}
        if extra:
            headers.update(extra)
        return headers

    def get_persons(self) -> list[dict[str, Any]]:
        if not self.base_url or not self.config.api_key:
            return []
        url = f"{self.base_url}/emby/Persons"
        resp = self.http.request(
            "GET",
            url,
            params={"api_key": self.config.api_key},
            headers=self._auth_headers(),
        )
        data = resp.json()
        return list(data.get("Items", []))

    def upload_actor_image(self, actor_id: str, pic_path: str | Path) -> bool:
        p = Path(pic_path)
        if not p.exists() or not self.base_url or not self.config.api_key:
            return False
        content_type = _MIME_BY_SUFFIX.get(p.suffix.lower(), "image/jpeg")
        payload = base64.b64encode(p.read_bytes())
        url = f"{self.base_url}/emby/Items/{actor_id}/Images/Primary"
        resp = self.http.request(
            "POST",
            url,
            params={"api_key": self.config.api_key},
            headers=self._auth_headers({"Content-Type": content_type}),
            data=payload,  # type: ignore[arg-type]
        )
        return 200 <= resp.status_code < 300

    def sync_actor_folder(self, actor_dir: str | Path = "Actor", *, dry_run: bool = False) -> list[tuple[str, Path]]:
        """Match local actor photos against Emby/Jellyfin persons and upload missing avatars."""
        folder = Path(actor_dir)
        if not folder.exists():
            return []

        success_dir = folder / "Success"
        if not dry_run:
            success_dir.mkdir(parents=True, exist_ok=True)

        available = {p.name: p for p in folder.iterdir() if p.is_file() and p.suffix.lower() in _MIME_BY_SUFFIX}
        matched: list[tuple[str, Path]] = []

        for actor in self.get_persons():
            name = str(actor.get("Name", "")).strip()
            actor_id = str(actor.get("Id", "")).strip()
            if not name or not actor_id:
                continue

            pic: Path | None = None
            candidates = [name] + [alias.strip() for alias in re.split(r"[,，()（）]", name) if alias.strip()]
            for cand in candidates:
                for ext in (".jpg", ".jpeg", ".png", ".webp"):
                    if f"{cand}{ext}" in available:
                        pic = available[f"{cand}{ext}"]
                        break
                if pic:
                    break

            if pic is None:
                continue

            has_image = bool(actor.get("ImageTags"))
            already_synced = (success_dir / pic.name).exists()
            if has_image and already_synced:
                continue

            if not dry_run:
                if self.upload_actor_image(actor_id, pic):
                    shutil.copy2(pic, success_dir / pic.name)
                    matched.append((name, pic))
            else:
                matched.append((name, pic))

        return matched
