"""CLI smoke tests and repository hygiene checks (zero Baidu API / deprecated Pillow API)."""

from __future__ import annotations

import io
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from PIL import Image

from avdc.cli import main as cli_main


class TestCliAndHygiene(unittest.TestCase):
    def test_cli_parse_subcommand(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "SSNI-644-C.mp4").write_bytes(b"video")
            (root / "FC2-PPV-123456.mkv").write_bytes(b"video")

            proc = subprocess.run(
                [sys.executable, "-m", "avdc", "parse", str(root)],
                capture_output=True,
                text=True,
                check=True,
            )
            self.assertIn("SSNI-644", proc.stdout)
            self.assertIn("FC2-123456", proc.stdout)
            self.assertIn("SUB", proc.stdout)

    def test_cli_crop_subcommand(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            tdir = Path(tmp)
            src = tdir / "thumb.jpg"
            dst = tdir / "poster.jpg"
            buf = io.BytesIO()
            Image.new("RGB", (800, 538), (10, 20, 30)).save(buf, format="JPEG")
            src.write_bytes(buf.getvalue())

            rc = cli_main(["crop", str(src), str(dst), "--mode", "0"])
            self.assertEqual(rc, 0)
            self.assertTrue(dst.exists())

    def test_zero_baidu_api_or_removed_pillow_antialias(self) -> None:
        repo_root = Path(".")
        for py_file in list(repo_root.glob("avdc/**/*.py")) + [repo_root / "AVDC_Main.py"]:
            text = py_file.read_text(encoding="utf-8")
            self.assertNotIn("AipBodyAnalysis", text, f"Baidu API found in {py_file}")
            self.assertNotIn("baidu-aip", text, f"baidu-aip found in {py_file}")
            self.assertNotIn("Image.ANTIALIAS", text, f"Removed Pillow API found in {py_file}")


if __name__ == "__main__":
    unittest.main()
