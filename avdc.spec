# -*- mode: python ; coding: utf-8 -*-
"""PyInstaller specification for AVDC v4.0 standalone portable bundle (--onedir)."""

from pathlib import Path
import sys

block_cipher = None
root = Path(SPECPATH)  # type: ignore[name-defined]

datas = [
    (str(root / "avdc" / "web_assets" / "index.html"), "avdc/web_assets"),
    (str(root / "Img"), "Img"),
    (str(root / "config.ini"), "."),
]

hiddenimports = [
    "avdc.scrapers.avsox",
    "avdc.scrapers.dmm",
    "avdc.scrapers.jav321",
    "avdc.scrapers.javbus",
    "avdc.scrapers.javdb",
    "avdc.scrapers.mgstage",
    "avdc.scrapers.xcity",
    "lxml._elementpath",
    "socksio",
    "curl_cffi",
    "curl_cffi.requests",
]

excludes = [
    "PyQt5",
    "PySide6",
    "tkinter",
    "matplotlib",
    "numpy",
    "scipy",
    "pandas",
    "pytest",
]

icon_file = str(root / "Img" / "AVDC.ico") if sys.platform.startswith("win") else None

a = Analysis(
    [str(root / "avdc_launcher.py")],
    pathex=[str(root)],
    binaries=[],
    datas=datas,
    hiddenimports=hiddenimports,
    hookspath=[],
    hooksconfig={},
    runtime_hooks=[],
    excludes=excludes,
    win_no_prefer_redirects=False,
    win_private_assemblies=False,
    cipher=block_cipher,
    noarchive=False,
)

pyz = PYZ(a.pure, a.zipped_data, cipher=block_cipher)

exe = EXE(
    pyz,
    a.scripts,
    [],
    exclude_binaries=True,
    name="AVDC",
    debug=False,
    bootloader_ignore_signals=False,
    strip=False,
    upx=True,
    console=True,
    icon=icon_file,
)

coll = COLLECT(
    exe,
    a.binaries,
    a.zipfiles,
    a.datas,
    strip=False,
    upx=True,
    upx_exclude=[],
    name="AVDC",
)
