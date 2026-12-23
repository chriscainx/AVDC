"""Pillow 10/11-compatible image verification, geometric cropping, and watermarking.

All Baidu AI / cloud face-detection dependencies have been removed.
"""

from __future__ import annotations

from pathlib import Path

from PIL import Image, ImageFilter

from avdc.models import MarkConfig

_RESAMPLE_LANCZOS = getattr(Image, "Resampling", Image).LANCZOS

_POS_ORDER = {
    "top_left": 0,
    "top_right": 1,
    "bottom_right": 2,
    "bottom_left": 3,
}


def is_valid_image(path: str | Path) -> bool:
    """Return True if path exists and can be fully decoded by Pillow."""
    try:
        with Image.open(path) as img:
            img.load()
        return True
    except (FileNotFoundError, OSError):
        return False


def crop_poster_from_thumb(
    thumb_path: str | Path,
    poster_path: str | Path,
    *,
    mode: int = 1,
) -> Path:
    """Create a 2:3-friendly poster from a landscape thumb using pure geometric cropping.

    mode == 1: Standard DVD jacket right-half crop (w / 1.9 .. w).
    mode == 0: Centered 2:3 crop (replaces legacy Baidu AI face-detection crop).
    """
    src = Path(thumb_path)
    dst = Path(poster_path)
    with Image.open(src) as img:
        w, h = img.size
        if mode == 1:
            crop_box = (int(w / 1.9), 0, w, h)
        else:
            if h / w <= 1.5:
                target_w = min(w, int(h / 1.5))
                left = max(0, (w - target_w) // 2)
                crop_box = (left, 0, left + target_w, h)
            else:
                target_h = min(h, int(w * 1.5))
                crop_box = (0, 0, w, target_h)
        cropped = img.crop(crop_box)
        if cropped.mode not in ("RGB", "L"):
            cropped = cropped.convert("RGB")
        cropped.save(dst, quality=95)
    return dst


def fix_poster_aspect(poster_path: str | Path) -> None:
    """Pad non-2:3 posters with a Gaussian-blurred background so media servers don't stretch them."""
    p = Path(poster_path)
    if not p.exists():
        return
    with Image.open(p) as pic:
        width, height = pic.size
        ratio = width / height if height else 0
        if (2 / 3 - 0.05) <= ratio <= (2 / 3 + 0.05):
            return
        target_height = int(1.5 * width)
        if target_height <= height:
            return
        rgb_pic = pic.convert("RGB")
        bg = rgb_pic.resize((width, target_height), _RESAMPLE_LANCZOS)
        bg = bg.filter(ImageFilter.GaussianBlur(radius=50))
        y_offset = (target_height - height) // 2
        bg.paste(rgb_pic, (0, y_offset))
        bg.save(p, quality=95)


def apply_watermarks(
    image_path: str | Path,
    mark_config: MarkConfig,
    *,
    has_cn_sub: bool = False,
    is_leak: bool = False,
    is_uncensored: bool = False,
    assets_dir: str | Path = "Img",
) -> list[str]:
    """Overlay enabled transparent PNG badges clockwise starting from mark_pos."""
    img_path = Path(image_path)
    if not img_path.exists():
        return []

    enabled = mark_config.enabled_marks
    marks_to_apply: list[tuple[str, str]] = []
    if has_cn_sub and "SUB" in enabled:
        marks_to_apply.append(("SUB", "SUB.png"))
    if is_leak and "LEAK" in enabled:
        marks_to_apply.append(("LEAK", "LEAK.png"))
    if is_uncensored and "UNCENSORED" in enabled:
        marks_to_apply.append(("UNCENSORED", "UNCENSORED.png"))

    if not marks_to_apply:
        return []

    size_divisor = max(2, 14 - int(mark_config.mark_size))
    corner_idx = _POS_ORDER.get(mark_config.mark_pos, 0)
    assets = Path(assets_dir)
    applied: list[str] = []

    with Image.open(img_path) as base_img:
        canvas = base_img.convert("RGB")
        for label, filename in marks_to_apply:
            badge_path = assets / filename
            if not badge_path.exists():
                continue
            with Image.open(badge_path) as badge:
                badge_rgba = badge.convert("RGBA")
                target_h = max(1, int(canvas.height / size_divisor))
                target_w = max(1, int(target_h * badge_rgba.width / badge_rgba.height))
                resized = badge_rgba.resize((target_w, target_h), _RESAMPLE_LANCZOS)
                positions = [
                    (0, 0),
                    (canvas.width - target_w, 0),
                    (canvas.width - target_w, canvas.height - target_h),
                    (0, canvas.height - target_h),
                ]
                canvas.paste(resized, positions[corner_idx], mask=resized.split()[3])
                corner_idx = (corner_idx + 1) % 4
                applied.append(label)
        if applied:
            canvas.save(img_path, quality=95)

    return applied
