"""Unit tests for HttpClient and BaseScraper helpers."""

from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

import httpx

from avdc.http_client import HttpClient, HttpError
from avdc.models import MovieMetadata, ProxyConfig
from avdc.scrapers.base import (
    BaseScraper,
    ensure_absolute_url,
    extract_year,
    parse_html,
    xpath_first,
    xpath_list,
)


class _DummyScraper(BaseScraper):
    name = "dummy"

    def _scrape_impl(
        self,
        number: str,
        *,
        appoint_url: str = "",
        is_uncensored: bool = False,
        is_western: bool = False,
    ) -> MovieMetadata:
        html = self.http.get_text(appoint_url or f"https://example.test/{number}")
        tree = parse_html(html)
        return MovieMetadata(
            number=number,
            title=xpath_first(tree, "//h1/text()"),
            tags=xpath_list(tree, "//span[@class='tag']/text()"),
            website=appoint_url or f"https://example.test/{number}",
        )


class TestHttpAndBase(unittest.TestCase):
    def test_retry_and_success(self) -> None:
        attempts = {"count": 0}

        def handler(request: httpx.Request) -> httpx.Response:
            attempts["count"] += 1
            if attempts["count"] < 2:
                return httpx.Response(503, text="busy")
            return httpx.Response(200, text="<html><h1>Title OK</h1><span class='tag'>T1</span><span class='tag'>T1</span><span class='tag'>T2</span></html>")

        transport = httpx.MockTransport(handler)
        with HttpClient(ProxyConfig(retry=3), transport=transport, backoff_base=0.0) as client:
            scraper = _DummyScraper(client)
            meta = scraper.scrape("SSNI-001")
            self.assertEqual(attempts["count"], 2)
            self.assertTrue(meta.is_valid)
            self.assertEqual(meta.title, "Title OK")
            self.assertEqual(meta.tags, ["T1", "T2"])
            self.assertEqual(meta.source, "dummy")

    def test_timeout_maps_to_timeout_website(self) -> None:
        def handler(request: httpx.Request) -> httpx.Response:
            raise httpx.ConnectTimeout("timed out")

        transport = httpx.MockTransport(handler)
        with HttpClient(ProxyConfig(retry=2), transport=transport, backoff_base=0.0) as client:
            with self.assertRaises(HttpError):
                client.get_text("https://example.test/fail")
            meta = _DummyScraper(client).scrape("SSNI-404")
            self.assertEqual(meta.website, "timeout")
            self.assertFalse(meta.is_valid)

    def test_download_file_and_url_helpers(self) -> None:
        def handler(request: httpx.Request) -> httpx.Response:
            return httpx.Response(200, content=b"PNGDATA")

        with tempfile.TemporaryDirectory() as tmp:
            dest = Path(tmp) / "sub" / "cover.jpg"
            with HttpClient(transport=httpx.MockTransport(handler), backoff_base=0.0) as client:
                out = client.download_file("https://example.test/cover.jpg", dest)
                self.assertEqual(out.read_bytes(), b"PNGDATA")

        self.assertEqual(extract_year("2024-05-19"), "2024")
        self.assertEqual(ensure_absolute_url("https://example.com", "/img/a.jpg"), "https://example.com/img/a.jpg")
        self.assertEqual(ensure_absolute_url("https://example.com", "//cdn.example.com/a.jpg"), "https://cdn.example.com/a.jpg")


if __name__ == "__main__":
    unittest.main()
