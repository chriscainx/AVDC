"""Integration tests for NFO generation, Pillow 11 image ops, Emby sync, and ScrapingPipeline."""

from __future__ import annotations

import io
import tempfile
import unittest
import xml.etree.ElementTree as ET
from pathlib import Path

import httpx
from PIL import Image

from avdc.emby import EmbyClient
from avdc.http_client import HttpClient
from avdc.image_ops import apply_watermarks, crop_poster_from_thumb, fix_poster_aspect
from avdc.models import AppConfig, EmbyConfig, MarkConfig, MovieMetadata, ProxyConfig
from avdc.nfo import build_nfo_xml
from avdc.pipeline import ScrapingPipeline


def _make_jpeg_bytes(width: int = 800, height: int = 538, color: tuple[int, int, int] = (40, 120, 200)) -> bytes:
    buf = io.BytesIO()
    Image.new("RGB", (width, height), color).save(buf, format="JPEG")
    return buf.getvalue()


class TestMediaAndPipeline(unittest.TestCase):
    def test_nfo_escapes_xml_special_chars(self) -> None:
        meta = MovieMetadata(
            number="SSNI-999",
            title="A & B <Special> \"Quote\"",
            outline="Plot with <tags> & ampersands > all",
            actors=["Actor & Co"],
            studio="S1 & Partners",
            year="2024",
            release="2024-06-01",
            tags=["Tag<1>", "Drama & Action"],
            cover="https://example.test/c.jpg",
            website="https://example.test/SSNI-999",
        )
        xml_str = build_nfo_xml(
            meta,
            name_file="SSNI-999-C",
            naming_media_template="number-title",
            has_cn_sub=True,
            is_leak=True,
        )
        # Must parse cleanly as valid XML
        root = ET.fromstring(xml_str)
        self.assertEqual(root.tag, "movie")
        self.assertEqual(root.findtext("outline"), "Plot with <tags> & ampersands > all")
        self.assertIn("中文字幕", [e.text for e in root.findall("tag")])
        self.assertIn("流出", [e.text for e in root.findall("tag")])

    def test_pillow11_crop_aspect_and_watermark(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            tdir = Path(tmp)
            thumb = tdir / "thumb.jpg"
            poster = tdir / "poster.jpg"
            thumb.write_bytes(_make_jpeg_bytes(800, 538))

            # Mode 1 (DVD right-half crop)
            crop_poster_from_thumb(thumb, poster, mode=1)
            with Image.open(poster) as p_img:
                self.assertGreater(p_img.height, p_img.width)

            # Mode 0 (centered geometric crop, no Baidu API)
            poster_center = tdir / "poster_center.jpg"
            crop_poster_from_thumb(thumb, poster_center, mode=0)
            with Image.open(poster_center) as c_img:
                self.assertAlmostEqual(c_img.width / c_img.height, 2 / 3, delta=0.05)

            # Aspect ratio blur padding on wide image
            wide = tdir / "wide.jpg"
            wide.write_bytes(_make_jpeg_bytes(600, 300))
            fix_poster_aspect(wide)
            with Image.open(wide) as w_img:
                self.assertEqual(w_img.size, (600, 900))

            # Watermark using real Img/*.png assets (verifies Pillow 11 LANCZOS)
            applied = apply_watermarks(
                poster,
                MarkConfig(mark_size=3, mark_type="SUB,LEAK,UNCENSORED", mark_pos="top_left"),
                has_cn_sub=True,
                is_leak=True,
                is_uncensored=False,
                assets_dir="Img",
            )
            self.assertEqual(applied, ["SUB", "LEAK"])

    def test_emby_client_mime_and_https(self) -> None:
        seen_requests: list[tuple[str, str, str | None]] = []

        def handler(request: httpx.Request) -> httpx.Response:
            seen_requests.append((request.method, str(request.url), request.headers.get("content-type")))
            if request.method == "GET":
                return httpx.Response(
                    200,
                    json={"Items": [{"Name": "ActorA", "Id": "42", "ImageTags": {}}]},
                )
            return httpx.Response(204)

        with tempfile.TemporaryDirectory() as tmp:
            actor_dir = Path(tmp) / "Actor"
            actor_dir.mkdir()
            (actor_dir / "ActorA.jpg").write_bytes(_make_jpeg_bytes(100, 100))

            with HttpClient(transport=httpx.MockTransport(handler), backoff_base=0.0) as client:
                emby = EmbyClient(EmbyConfig(emby_url="https://emby.local:8920", api_key="secret"), client)
                synced = emby.sync_actor_folder(actor_dir)
                self.assertEqual(len(synced), 1)
                self.assertEqual(synced[0][0], "ActorA")
                self.assertTrue((actor_dir / "Success" / "ActorA.jpg").exists())

        post_req = [r for r in seen_requests if r[0] == "POST"][0]
        self.assertTrue(post_req[1].startswith("https://emby.local:8920/emby/Items/42/Images/Primary"))
        # Regression check: .jpg must be image/jpeg (legacy inverted it to image/png!)
        self.assertEqual(post_req[2], "image/jpeg")

    def test_end_to_end_pipeline(self) -> None:
        cover_bytes = _make_jpeg_bytes(800, 538)

        def handler(request: httpx.Request) -> httpx.Response:
            url = str(request.url)
            if "javbus.com/search" in url:
                return httpx.Response(
                    200,
                    text='<html><div id="waterfall"><a class="movie-box" href="/SSNI-644"><date>SSNI-644</date></a></div></html>',
                )
            if "javbus.com/SSNI-644" in url:
                return httpx.Response(
                    200,
                    text=(
                        '<html><div class="container"><h3>SSNI-644 Pipe & Test</h3></div>'
                        '<a class="bigImage" href="/pics/cover.jpg"></a>'
                        '<p><span>識別碼:</span><span>SSNI-644</span></p>'
                        '<p><span>發行日期:</span> 2024-01-01</p>'
                        '<p><span>製作商:</span><a>S1</a></p>'
                        '<div class="star-name"><a>ActorA</a></div></html>'
                    ),
                )
            if "pics/cover.jpg" in url:
                return httpx.Response(200, content=cover_bytes)
            return httpx.Response(404, text="not found")

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            video = root / "SSNI-644-C.mp4"
            sub = root / "SSNI-644-C.srt"
            video.write_bytes(b"fake-video-data")
            sub.write_text("1\n00:00:01,000 --> 00:00:02,000\nHello\n", encoding="utf-8")

            cfg = AppConfig()
            cfg.media.media_path = str(root)
            progress_events: list[tuple[int, int]] = []

            with HttpClient(ProxyConfig(retry=1), transport=httpx.MockTransport(handler), backoff_base=0.0) as client:
                pipeline = ScrapingPipeline(
                    cfg,
                    client,
                    assets_dir="Img",
                    on_progress=lambda cur, tot: progress_events.append((cur, tot)),
                )
                results = pipeline.process_directory(root)

            self.assertEqual(len(results), 1)
            res = results[0]
            self.assertEqual(res.status, "success")
            self.assertEqual(progress_events, [(1, 1)])
            self.assertIsNotNone(res.output_dir)
            assert res.output_dir is not None
            self.assertTrue((res.output_dir / "SSNI-644-C.mp4").exists())
            self.assertTrue((res.output_dir / "SSNI-644-C.srt").exists())
            self.assertTrue((res.output_dir / "SSNI-644-C.nfo").exists())
            self.assertTrue((res.output_dir / "SSNI-644-C-poster.jpg").exists())
            self.assertTrue((res.output_dir / "SSNI-644-C-fanart.jpg").exists())
            self.assertTrue((res.output_dir / "SSNI-644-C-thumb.jpg").exists())
            # Verify generated NFO parses cleanly as XML
            ET.fromstring((res.output_dir / "SSNI-644-C.nfo").read_text(encoding="utf-8"))


if __name__ == "__main__":
    unittest.main()
