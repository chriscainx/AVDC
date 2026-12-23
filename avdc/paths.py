"""Path resolution helpers that work both from source and inside PyInstaller bundles."""

from __future__ import annotations

import sys
from pathlib import Path


def is_frozen() -> bool:
    """Return True when running inside a PyInstaller frozen executable."""
    return bool(getattr(sys, "frozen", False))


def get_bundle_dir() -> Path:
    """Return the root directory containing bundled read-only assets."""
    if is_frozen():
        meipass = getattr(sys, "_MEIPASS", None)
        if meipass:
            return Path(meipass)
        return Path(sys.executable).resolve().parent
    return Path(__file__).resolve().parent.parent


def get_app_dir() -> Path:
    """Return the writable application directory (beside the executable when frozen, else CWD)."""
    if is_frozen():
        return Path(sys.executable).resolve().parent
    return Path.cwd()


def resolve_asset_path(*parts: str) -> Path:
    """Resolve a bundled asset path (e.g. `Img`, `avdc/web_assets/index.html`)."""
    candidate = get_bundle_dir().joinpath(*parts)
    if candidate.exists():
        return candidate
    return Path.cwd().joinpath(*parts)


def resolve_config_path(explicit: str | Path | None = None) -> Path:
    """Resolve writable config.ini path, defaulting beside the executable when frozen."""
    if explicit:
        p = Path(explicit)
        if p.is_absolute():
            return p
        if is_frozen():
            return get_app_dir() / p
        return p
    return get_app_dir() / "config.ini"
