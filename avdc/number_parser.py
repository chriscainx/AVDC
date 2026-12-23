"""Filename normalization, movie discovery, and number extraction."""

from __future__ import annotations

import os
import re
from pathlib import Path

from avdc.models import AppConfig, MediaFileInfo

_INVALID_FS_CHARS = re.compile(r'[\\/:*?"<>|]')
_RE_PART = re.compile(r"-(?:CD|cd)\d+")
_RE_DATE_SUFFIX = re.compile(r"-\d{4}-\d{1,2}-\d{1,2}")
_RE_DATE_PREFIX = re.compile(r"\d{4}-\d{1,2}-\d{1,2}-")
_RE_WESTERN = re.compile(r"[a-zA-Z]+\.\d{2}\.\d{2}\.\d{2}")
_RE_XXX_AV = re.compile(r"XXX-AV-\d{4,}", re.IGNORECASE)
_RE_FC2 = re.compile(r"FC2-(?:PPV-)?(\d{5,})", re.IGNORECASE)
_RE_AMATEUR_NUM = re.compile(r"\d+[a-zA-Z]+-\d+")
_RE_STD_NUM = re.compile(r"[a-zA-Z]+-\d+")
_RE_ALPHA_SUB = re.compile(r"[a-zA-Z]+-[a-zA-Z]\d+")
_RE_NUM_ALPHA = re.compile(r"\d+-[a-zA-Z]+")
_RE_NUM_DASH_NUM = re.compile(r"\d+-\d+")
_RE_NUM_UNDER_NUM = re.compile(r"\d+_\d+")
_RE_UNCENSORED_START = re.compile(r"^\d{4,}|^n\d{4}", re.IGNORECASE)
_RE_DMM_CID = re.compile(r"^[a-zA-Z]{2,}00\d{3,}$")


def sanitize_filename(value: str) -> str:
    """Remove filesystem-unsafe characters from a metadata string."""
    return _INVALID_FS_CHARS.sub("", value).strip()


def escape_path(path: str, escape_literals: str) -> str:
    """Remove escaped literal characters as configured in [escape]."""
    result = path
    for literal in escape_literals:
        result = result.replace("\\" + literal, "")
    return result


def is_uncensored(number: str, uncensored_prefix: str = "S2M|BT|LAF|SMD") -> bool:
    """Determine whether a movie number corresponds to an uncensored release."""
    if _RE_UNCENSORED_START.match(number) or "HEYZO" in number.upper():
        return True
    prefixes = [p.strip().upper() for p in uncensored_prefix.split("|") if p.strip()]
    upper_num = number.upper()
    return any(pre in upper_num for pre in prefixes)


def is_dmm_cid(number: str) -> bool:
    """Return True if number looks like a raw FANZA/DMM CID (e.g. ssni00321)."""
    return bool(_RE_DMM_CID.match(number))


def is_western_number(number: str) -> bool:
    """Return True if number looks like a Western release (e.g. sexart.15.06.14)."""
    return bool(_RE_WESTERN.search(number))


def extract_part(filepath: str | Path) -> str:
    """Extract multi-disc suffix like -CD1 or -cd2."""
    match = _RE_PART.search(Path(filepath).name)
    return match.group(0) if match else ""


def extract_number(filepath: str | Path, escape_string: str = "") -> str:
    """Extract canonical movie number from a media filepath."""
    name = Path(filepath).name
    # Strip trailing -C / -c subtitle marker before extension
    stem = Path(re.sub(r"-[cC](?=\.[^.]+$)", "", name)).stem

    if escape_string:
        for token in re.split(r"[,，]", escape_string):
            token = token.strip()
            if token and token in stem:
                stem = stem.replace(token, "")

    part = _RE_PART.search(stem)
    if part:
        stem = stem.replace(part.group(0), "")

    stem = _RE_DATE_SUFFIX.sub("", stem)
    stem = _RE_DATE_PREFIX.sub("", stem)
    stem = stem.strip(" .-_")

    if m := _RE_WESTERN.search(stem):
        return m.group(0)
    if m := _RE_XXX_AV.search(stem):
        return m.group(0).upper()

    if "-" in stem or "_" in stem:
        # Fixed legacy bug: previously `if 'FC2' or 'fc2' in filename:` was always True
        if "FC2" in stem.upper():
            normalized = re.sub(r"PPV[-_]?", "", stem.upper()).replace("_", "-").replace("--", "-")
            if m := _RE_FC2.search(normalized):
                return f"FC2-{m.group(1)}"

        if m := _RE_AMATEUR_NUM.search(stem):
            return m.group(0).upper()
        if m := _RE_STD_NUM.search(stem):
            return m.group(0).upper()
        if m := _RE_ALPHA_SUB.search(stem):
            return m.group(0).upper()
        if m := _RE_NUM_ALPHA.search(stem):
            return m.group(0).upper()
        if m := _RE_NUM_DASH_NUM.search(stem):
            return m.group(0)
        if m := _RE_NUM_UNDER_NUM.search(stem):
            return m.group(0)
        return stem

    # Handle numbers without hyphen (e.g. MIDE139 -> MIDE-139, keep DMM CID ssni00644)
    digits = re.findall(r"\d+", stem)
    chars = re.findall(r"[a-zA-Z]+", stem)
    if digits and chars and len(digits[0]) <= 4 and len(chars[0]) > 1:
        return f"{chars[0].upper()}-{digits[0]}"
    return stem


def parse_media_file(filepath: str | Path, config: AppConfig) -> MediaFileInfo:
    """Parse number and feature flags (part, subtitles, leak, uncensored) from filepath."""
    p = Path(filepath)
    name = p.name
    number = extract_number(p, config.escape.string)
    part = extract_part(p)
    has_cn_sub = bool(re.search(r"-[cC]\.", name)) or ("中文" in str(p)) or ("字幕" in str(p))
    is_leak = "流出" in name
    uncensored = is_uncensored(number, config.uncensored.uncensored_prefix)
    return MediaFileInfo(
        filepath=p,
        number=number,
        part=part,
        has_cn_sub=has_cn_sub,
        is_leak=is_leak,
        is_uncensored=uncensored,
    )


def discover_movies(
    media_path: str | Path,
    media_extensions: set[str],
    escape_folders: str = "",
) -> list[Path]:
    """Recursively discover media files while skipping hidden files and excluded folders."""
    root_path = Path(media_path)
    if not root_path.exists():
        return []

    excluded = [f.strip() for f in re.split(r"[,，]", escape_folders) if f.strip()]
    results: list[Path] = []

    for root, dirs, files in os.walk(root_path):
        # Prune excluded directories in-place for efficiency
        dirs[:] = [d for d in dirs if not d.startswith(".") and d not in excluded]
        root_str = root.replace("\\", "/")
        if any(folder in root_str.split("/") for folder in excluded):
            continue
        for fname in sorted(files):
            if fname.startswith("."):
                continue
            ext = Path(fname).suffix.lower()
            if ext in media_extensions:
                results.append(Path(root) / fname)

    return sorted(results)
