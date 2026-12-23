"""Tests for standalone desktop launcher, PyInstaller path resolution, spec, and workflow."""

from __future__ import annotations

import socket
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

import avdc_launcher
from avdc import paths


class TestLauncherAndPackaging(unittest.TestCase):
    def test_paths_normal_and_frozen_mode(self) -> None:
        self.assertFalse(paths.is_frozen())
        self.assertTrue(paths.resolve_asset_path("Img").exists())
        self.assertTrue(paths.resolve_asset_path("avdc", "web_assets", "index.html").exists())

        with tempfile.TemporaryDirectory() as tmp:
            fake_meipass = Path(tmp) / "_internal"
            fake_exe_dir = Path(tmp) / "AVDC"
            (fake_meipass / "Img").mkdir(parents=True)
            fake_exe_dir.mkdir(parents=True)
            fake_exe = fake_exe_dir / "AVDC"

            with (
                mock.patch.object(sys, "frozen", True, create=True),
                mock.patch.object(sys, "_MEIPASS", str(fake_meipass), create=True),
                mock.patch.object(sys, "executable", str(fake_exe)),
            ):
                self.assertTrue(paths.is_frozen())
                self.assertEqual(paths.get_bundle_dir(), fake_meipass)
                self.assertEqual(paths.get_app_dir(), fake_exe_dir.resolve())
                self.assertEqual(paths.resolve_asset_path("Img"), fake_meipass / "Img")
                self.assertEqual(paths.resolve_config_path(), fake_exe_dir.resolve() / "config.ini")

    def test_find_available_port_fallback(self) -> None:
        with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as occupied:
            occupied.bind(("127.0.0.1", 0))
            occupied.listen(1)
            busy_port = occupied.getsockname()[1]

            chosen = avdc_launcher.find_available_port("127.0.0.1", preferred=busy_port)
            self.assertNotEqual(chosen, busy_port)
            self.assertGreater(chosen, 0)

    def test_ensure_config_exists_and_version_cli(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            cfg = Path(tmp) / "sub" / "config.ini"
            avdc_launcher.ensure_config_exists(cfg)
            self.assertTrue(cfg.exists())
            self.assertIn("[http]", cfg.read_text(encoding="utf-8"))

        proc = subprocess.run(
            [sys.executable, "avdc_launcher.py", "--version"],
            capture_output=True,
            text=True,
            check=True,
        )
        self.assertIn("AVDC 4.0.0", proc.stdout)

    def test_spec_and_github_workflow_valid(self) -> None:
        spec_text = Path("avdc.spec").read_text(encoding="utf-8")
        compile(spec_text, "avdc.spec", "exec")
        self.assertIn("avdc_launcher.py", spec_text)
        self.assertIn("avdc/web_assets", spec_text)
        self.assertIn("PySide6", spec_text)  # excluded to keep bundle lean

        wf_path = Path(".github/workflows/release.yml")
        self.assertTrue(wf_path.exists())
        wf_text = wf_path.read_text(encoding="utf-8")
        try:
            import yaml  # type: ignore[import-untyped]

            parsed = yaml.safe_load(wf_text)
            self.assertIn("jobs", parsed)
            self.assertIn("test", parsed["jobs"])
            self.assertIn("build", parsed["jobs"])
            self.assertIn("release", parsed["jobs"])
        except ImportError:
            for key in ("jobs:", "test:", "build:", "release:", "pyinstaller --clean --noconfirm avdc.spec"):
                self.assertIn(key, wf_text)


if __name__ == "__main__":
    unittest.main()
