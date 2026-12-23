"""Unit tests for typed AppConfig, MovieMetadata, and number extraction."""

from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

from avdc.models import AppConfig, MovieMetadata
from avdc.number_parser import (
    discover_movies,
    extract_number,
    extract_part,
    is_dmm_cid,
    is_uncensored,
    parse_media_file,
    sanitize_filename,
)


class TestAppConfig(unittest.TestCase):
    def test_load_repo_config_and_roundtrip(self) -> None:
        cfg = AppConfig.from_ini("config.ini")
        self.assertEqual(cfg.common.website, "all")
        self.assertEqual(cfg.proxy.type, "no")
        self.assertIsNone(cfg.proxy.to_httpx_proxy())
        self.assertEqual(cfg.emby.api_key, "")
        self.assertEqual(cfg.domains.javbus, "https://www.javbus.com")

        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "saved.ini"
            cfg.proxy.type = "socks5"
            cfg.proxy.proxy = "127.0.0.1:10808"
            cfg.to_ini(out)

            reloaded = AppConfig.from_ini(out)
            self.assertEqual(reloaded.proxy.type, "socks5")
            self.assertEqual(reloaded.proxy.to_httpx_proxy(), "socks5h://127.0.0.1:10808")
            self.assertEqual(reloaded.domains.dmm, "https://www.dmm.co.jp")

    def test_metadata_render_template(self) -> None:
        meta = MovieMetadata(
            number="SSNI-644",
            title='Sample: <Title> & "Quote" / Test',
            actors=["ActorA", "ActorB"],
            release="2020/01/01",
            studio="S1",
        )
        rendered = meta.render_template("actor/number-title-release")
        self.assertNotIn("<", rendered)
        self.assertNotIn(":", rendered)
        self.assertTrue(rendered.startswith("ActorA,ActorB/SSNI-644-"))
        self.assertTrue(rendered.endswith("-2020-01-01"))


class TestNumberParser(unittest.TestCase):
    def test_standard_and_special_numbers(self) -> None:
        escape = "1080p,720p,22-sht.me,-HD"
        cases = [
            ("SSNI-644.mp4", "SSNI-644"),
            ("22-sht.me-abp-123-C.mp4", "ABP-123"),
            ("abp-123-CD1-C.mkv", "ABP-123"),
            ("259LUXU-1111.mp4", "259LUXU-1111"),
            ("FC2-PPV-1234567.mp4", "FC2-1234567"),
            ("fc2_ppv_987654.mp4", "FC2-987654"),
            # Legacy bug regression: non-FC2 filename containing PPV must NOT be corrupted by FC2 branch
            ("SSNI-123-1080p.mp4", "SSNI-123"),
            ("MIDE139.mp4", "MIDE-139"),
            ("ssni00644.mp4", "ssni00644"),
            ("111111-111.mp4", "111111-111"),
            ("032620_001.mp4", "032620_001"),
            ("HEYZO-1111.mp4", "HEYZO-1111"),
            ("sexart.15.06.14.mp4", "sexart.15.06.14"),
            ("xxx-av-12345.mp4", "XXX-AV-12345"),
            ("mkbd-s120.mp4", "MKBD-S120"),
        ]
        for filename, expected in cases:
            with self.subTest(filename=filename):
                self.assertEqual(extract_number(filename, escape), expected)

    def test_flags_and_classification(self) -> None:
        cfg = AppConfig()
        info = parse_media_file("/media/SSNI-100-CD2-C-流出.mp4", cfg)
        self.assertEqual(info.number, "SSNI-100")
        self.assertEqual(info.part, "-CD2")
        self.assertTrue(info.is_leak)
        self.assertFalse(info.is_uncensored)

        info_sub = parse_media_file("/media/ABP-999-C.mp4", cfg)
        self.assertTrue(info_sub.has_cn_sub)
        self.assertEqual(extract_part("ABP-999-cd1.mp4"), "-cd1")

        self.assertTrue(is_uncensored("111111-111"))
        self.assertTrue(is_uncensored("HEYZO-1000"))
        self.assertTrue(is_uncensored("SMD-115"))
        self.assertFalse(is_uncensored("SSNI-644"))
        self.assertTrue(is_dmm_cid("ssni00644"))
        self.assertFalse(is_dmm_cid("SSNI-644"))
        self.assertEqual(sanitize_filename('a/b:c*d?e"f<g>h|i'), "abcdefghi")

    def test_discover_movies(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "SSNI-100.MP4").write_bytes(b"video")
            (root / ".hidden.mp4").write_bytes(b"hidden")
            (root / "notes.txt").write_text("ignore", encoding="utf-8")
            (root / "sub").mkdir()
            (root / "sub" / "ABP-200.mkv").write_bytes(b"video")
            (root / "failed").mkdir()
            (root / "failed" / "BAD-001.mp4").write_bytes(b"ignore")

            found = discover_movies(root, {".mp4", ".mkv"}, "failed,JAV_output")
            names = [p.name for p in found]
            self.assertEqual(names, ["SSNI-100.MP4", "ABP-200.mkv"])


if __name__ == "__main__":
    unittest.main()
