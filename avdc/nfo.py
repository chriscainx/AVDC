"""XML-safe Kodi / Emby / Jellyfin NFO generator."""

from __future__ import annotations

import xml.etree.ElementTree as ET
from pathlib import Path

from avdc.models import MovieMetadata


def _add_text(parent: ET.Element, tag: str, text: str | None) -> None:
    if text is None:
        return
    cleaned = str(text).strip()
    if cleaned and cleaned.lower() != "unknown":
        elem = ET.SubElement(parent, tag)
        elem.text = cleaned


def build_nfo_xml(
    meta: MovieMetadata,
    *,
    name_file: str,
    naming_media_template: str,
    has_cn_sub: bool = False,
    is_leak: bool = False,
) -> str:
    """Serialize MovieMetadata into a properly escaped UTF-8 XML NFO string."""
    root = ET.Element("movie")

    media_title = meta.render_template(naming_media_template)
    _add_text(root, "title", media_title)
    ET.SubElement(root, "set")

    if meta.score:
        try:
            if float(meta.score) != 0.0:
                _add_text(root, "rating", meta.score)
        except ValueError:
            pass

    _add_text(root, "studio", meta.studio)
    _add_text(root, "year", meta.year)
    if meta.outline:
        _add_text(root, "outline", meta.outline)
        _add_text(root, "plot", meta.outline)
    _add_text(root, "runtime", meta.runtime.replace(" ", ""))
    _add_text(root, "director", meta.director)

    _add_text(root, "poster", f"{name_file}-poster.jpg")
    _add_text(root, "thumb", f"{name_file}-thumb.jpg")
    _add_text(root, "fanart", f"{name_file}-fanart.jpg")

    actors_map = dict(meta.actor_photo)
    for actor_name in meta.actors:
        actors_map.setdefault(actor_name, "")
    for actor_name, thumb_url in actors_map.items():
        name_clean = actor_name.strip()
        if not name_clean or name_clean.lower() == "unknown":
            continue
        actor_el = ET.SubElement(root, "actor")
        _add_text(actor_el, "name", name_clean)
        if thumb_url:
            _add_text(actor_el, "thumb", thumb_url)

    _add_text(root, "maker", meta.studio)
    if meta.publisher and meta.publisher != meta.studio:
        _add_text(root, "maker", meta.publisher)
    ET.SubElement(root, "label")

    derived_tags: list[str] = [t for t in meta.tags if t and t.lower() != "unknown"]
    if meta.imagecut == 3 or meta.is_uncensored:
        derived_tags.append("無碼")
    if is_leak:
        derived_tags.append("流出")
    if has_cn_sub:
        derived_tags.append("中文字幕")
    if meta.series:
        derived_tags.append(f"系列:{meta.series}")
    if meta.studio:
        derived_tags.append(f"製作:{meta.studio}")
    if meta.publisher:
        derived_tags.append(f"發行:{meta.publisher}")

    seen_tags: set[str] = set()
    unique_tags: list[str] = []
    for tag in derived_tags:
        if tag not in seen_tags:
            seen_tags.add(tag)
            unique_tags.append(tag)

    for tag in unique_tags:
        _add_text(root, "tag", tag)
    for tag in unique_tags:
        _add_text(root, "genre", tag)

    _add_text(root, "num", meta.number)
    if meta.release:
        _add_text(root, "premiered", meta.release)
        _add_text(root, "release", meta.release)
    _add_text(root, "cover", meta.cover)
    _add_text(root, "website", meta.website)

    ET.indent(root, space="  ")
    return '<?xml version="1.0" encoding="UTF-8"?>\n' + ET.tostring(root, encoding="unicode") + "\n"


def write_nfo_file(
    output_dir: str | Path,
    name_file: str,
    meta: MovieMetadata,
    *,
    naming_media_template: str,
    has_cn_sub: bool = False,
    is_leak: bool = False,
    overwrite: bool = False,
) -> Path:
    """Write `<name_file>.nfo` to `output_dir` and return its path."""
    out_dir = Path(output_dir)
    out_dir.mkdir(parents=True, exist_ok=True)
    nfo_path = out_dir / f"{name_file}.nfo"
    if nfo_path.exists() and not overwrite:
        return nfo_path
    xml_content = build_nfo_xml(
        meta,
        name_file=name_file,
        naming_media_template=naming_media_template,
        has_cn_sub=has_cn_sub,
        is_leak=is_leak,
    )
    nfo_path.write_text(xml_content, encoding="utf-8")
    return nfo_path
