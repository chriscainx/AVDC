"""Integration tests for the built-in WebUI server and REST API."""

from __future__ import annotations

import tempfile
import threading
import unittest
from pathlib import Path

import httpx

from avdc.models import AppConfig
from avdc.webui import create_web_server


class TestWebUI(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.tmp_dir = Path(self._tmp.name)
        self.cfg_path = self.tmp_dir / "config.ini"
        AppConfig().to_ini(self.cfg_path)

        self.server = create_web_server(host="127.0.0.1", port=0, config_path=self.cfg_path)
        self.port = self.server.server_address[1]
        self.base_url = f"http://127.0.0.1:{self.port}"
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    def tearDown(self) -> None:
        self.server.shutdown()
        self.server.server_close()
        self.thread.join(timeout=2)
        self._tmp.cleanup()

    def test_index_and_status(self) -> None:
        with httpx.Client(base_url=self.base_url) as client:
            r_home = client.get("/")
            self.assertEqual(r_home.status_code, 200)
            self.assertIn("AVDC", r_home.text)
            self.assertIn("分站 Cookie 注入", r_home.text)

            r_status = client.get("/api/status")
            self.assertEqual(r_status.status_code, 200)
            data = r_status.json()
            self.assertFalse(data["running"])
            self.assertEqual(data["version"], "4.0.0")

    def test_config_get_and_post_roundtrip(self) -> None:
        with httpx.Client(base_url=self.base_url) as client:
            cfg = client.get("/api/config").json()
            cfg["http"]["impersonate"] = "chrome131"
            cfg["rate_limit"]["javdb"] = 5.0
            cfg["cookies"]["javdb"] = "_jdb_session=web%3Dtest"

            r_save = client.post("/api/config", json=cfg)
            self.assertEqual(r_save.status_code, 200)

            reloaded = client.get("/api/config").json()
            self.assertEqual(reloaded["http"]["impersonate"], "chrome131")
            self.assertEqual(reloaded["rate_limit"]["javdb"], 5.0)
            self.assertEqual(reloaded["cookies"]["javdb"], "_jdb_session=web%3Dtest")

    def test_parse_endpoint(self) -> None:
        media_dir = self.tmp_dir / "movies"
        media_dir.mkdir()
        (media_dir / "SSNI-644-C.mp4").write_bytes(b"video")
        (media_dir / "FC2-PPV-777777.mkv").write_bytes(b"video")

        with httpx.Client(base_url=self.base_url) as client:
            resp = client.post("/api/parse", json={"path": str(media_dir)})
            self.assertEqual(resp.status_code, 200)
            items = resp.json()["items"]
            numbers = {it["number"] for it in items}
            self.assertEqual(numbers, {"SSNI-644", "FC2-777777"})


if __name__ == "__main__":
    unittest.main()
