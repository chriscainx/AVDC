"""Unit tests for enhanced HttpClient: per-site cookies, rate limiting, and curl_cffi backend."""

from __future__ import annotations

import sys
import tempfile
import types
import unittest
from pathlib import Path
from typing import Any

import httpx

from avdc.http_client import DomainRateLimiter, HttpClient
from avdc.models import (
    AppConfig,
    CookieConfig,
    DomainConfig,
    HttpBackendConfig,
    ProxyConfig,
    RateLimitConfig,
    parse_cookie_string,
)


class _FakeClock:
    def __init__(self, start: float = 100.0) -> None:
        self.now = start
        self.sleeps: list[float] = []

    def time(self) -> float:
        return self.now

    def sleep(self, seconds: float) -> None:
        self.sleeps.append(seconds)
        self.now += seconds


class TestHttpEnhanced(unittest.TestCase):
    def test_cookie_parser_and_ini_roundtrip_with_percent(self) -> None:
        parsed = parse_cookie_string(" _jdb_session=abc==; over18=1 ; empty=; badtoken; token=a%2Fb%3Dc ")
        self.assertEqual(
            parsed,
            {
                "_jdb_session": "abc==",
                "over18": "1",
                "empty": "",
                "token": "a%2Fb%3Dc",
            },
        )

        cfg = AppConfig.from_ini("config.ini")
        self.assertEqual(cfg.http.backend, "auto")
        self.assertEqual(cfg.http.impersonate, "chrome124")
        self.assertEqual(cfg.rate_limit.javdb, 3.0)
        self.assertEqual(cfg.cookies.for_site("dmm"), {"age_check_done": "1"})

        # Verify % in cookie values round-trips without ConfigParser interpolation errors
        cfg.cookies.javdb = "_jdb_session=val%2F123%3D%3D; over18=1"
        cfg.rate_limit.javdb = 4.5
        cfg.http.impersonate = "chrome131"

        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / "cfg.ini"
            cfg.to_ini(p)
            reloaded = AppConfig.from_ini(p)
            self.assertEqual(reloaded.http.impersonate, "chrome131")
            self.assertEqual(reloaded.rate_limit.javdb, 4.5)
            self.assertEqual(
                reloaded.cookies.for_site("javdb"),
                {"_jdb_session": "val%2F123%3D%3D", "over18": "1"},
            )

    def test_rate_limiter_per_site_isolation(self) -> None:
        clk = _FakeClock()
        limiter = DomainRateLimiter(
            RateLimitConfig(default=0.5, javdb=3.0, dmm=0.5),
            clock=clk.time,
            sleeper=clk.sleep,
        )

        # First javdb request: no sleep
        self.assertEqual(limiter.acquire("javdb.com", site="javdb"), 0.0)
        # Immediate dmm request: independent bucket, no sleep
        self.assertEqual(limiter.acquire("www.dmm.co.jp", site="dmm"), 0.0)
        # Second javdb request immediately: sleeps 3.0s
        self.assertAlmostEqual(limiter.acquire("javdb.com", site="javdb"), 3.0)
        # Second dmm request after 3.0s elapsed: no sleep needed
        self.assertEqual(limiter.acquire("www.dmm.co.jp", site="dmm"), 0.0)
        # Third dmm request immediately: sleeps 0.5s
        self.assertAlmostEqual(limiter.acquire("www.dmm.co.jp", site="dmm"), 0.5)
        self.assertEqual(clk.sleeps, [3.0, 0.5])

    def test_per_site_cookie_injection_and_override(self) -> None:
        captured_cookies: list[str] = []

        def handler(request: httpx.Request) -> httpx.Response:
            captured_cookies.append(request.headers.get("cookie", ""))
            return httpx.Response(200, text="ok")

        cfg = AppConfig(
            proxy=ProxyConfig(retry=1),
            rate_limit=RateLimitConfig(default=0.0, javdb=0.0, javbus=0.0, dmm=0.0),
            cookies=CookieConfig(
                javdb="_jdb_session=secret123; locale=zh",
                javbus="existmag=all",
            ),
            domains=DomainConfig(javdb="https://javdb522.com"),
        )

        with HttpClient.from_config(cfg, transport=httpx.MockTransport(handler), backoff_base=0.0) as client:
            # Auto-resolved via custom mirror domain in DomainConfig
            client.get_text("https://javdb522.com/v/abc")
            # Per-call cookie overrides config default
            client.get_text("https://javdb522.com/v/abc", cookies={"locale": "en", "extra": "1"})
            # JavBus receives only javbus cookies
            client.get_text("https://www.javbus.com/SSNI-644")

        self.assertIn("_jdb_session=secret123", captured_cookies[0])
        self.assertIn("locale=zh", captured_cookies[0])
        self.assertIn("_jdb_session=secret123", captured_cookies[1])
        self.assertIn("locale=en", captured_cookies[1])
        self.assertIn("extra=1", captured_cookies[1])
        self.assertIn("existmag=all", captured_cookies[2])
        self.assertNotIn("_jdb_session", captured_cookies[2])

    def test_curl_cffi_backend_fallback_and_mocked_session(self) -> None:
        # 1. Without curl_cffi installed: auto falls back to httpx, explicit raises RuntimeError
        with HttpClient(http_config=HttpBackendConfig(backend="auto")) as client:
            self.assertEqual(client.active_backend, "httpx")

        with self.assertRaises(RuntimeError):
            HttpClient(http_config=HttpBackendConfig(backend="curl_cffi"))

        # 2. Inject a mocked curl_cffi.requests module to verify TLS impersonation wiring
        created_sessions: list[dict[str, Any]] = []
        sent_requests: list[dict[str, Any]] = []

        class _FakeResp:
            status_code = 200
            content = b"curl-ok"
            text = "curl-ok"
            headers = {"content-type": "text/plain"}
            encoding = "utf-8"

        class _FakeSession:
            def __init__(self, **kwargs: Any) -> None:
                created_sessions.append(kwargs)

            def request(self, **kwargs: Any) -> _FakeResp:
                sent_requests.append(kwargs)
                return _FakeResp()

            def close(self) -> None:
                pass

        fake_pkg = types.ModuleType("curl_cffi")
        fake_req = types.ModuleType("curl_cffi.requests")
        fake_req.Session = _FakeSession  # type: ignore[attr-defined]
        fake_pkg.requests = fake_req  # type: ignore[attr-defined]

        old_pkg = sys.modules.get("curl_cffi")
        old_req = sys.modules.get("curl_cffi.requests")
        sys.modules["curl_cffi"] = fake_pkg
        sys.modules["curl_cffi.requests"] = fake_req
        try:
            clk = _FakeClock()
            cfg = AppConfig(
                proxy=ProxyConfig(type="socks5", proxy="127.0.0.1:10808", retry=1),
                http=HttpBackendConfig(backend="auto", impersonate="chrome131"),
                rate_limit=RateLimitConfig(javdb=2.0),
                cookies=CookieConfig(javdb="_jdb_session=xyz"),
            )
            with HttpClient.from_config(cfg, backoff_base=0.0, clock=clk.time, sleeper=clk.sleep) as client:
                self.assertEqual(client.active_backend, "curl_cffi")
                body1 = client.get_text("https://javdb.com/search?q=SSNI-644")
                body2 = client.get_text("https://javdb.com/v/abc")
                self.assertEqual(body1, "curl-ok")
                self.assertEqual(body2, "curl-ok")

            self.assertEqual(created_sessions[0]["impersonate"], "chrome131")
            self.assertEqual(
                created_sessions[0]["proxies"],
                {"http": "socks5h://127.0.0.1:10808", "https": "socks5h://127.0.0.1:10808"},
            )
            self.assertEqual(sent_requests[0]["cookies"], {"_jdb_session": "xyz"})
            self.assertEqual(clk.sleeps, [2.0])
        finally:
            if old_pkg is None:
                sys.modules.pop("curl_cffi", None)
            else:
                sys.modules["curl_cffi"] = old_pkg
            if old_req is None:
                sys.modules.pop("curl_cffi.requests", None)
            else:
                sys.modules["curl_cffi.requests"] = old_req


if __name__ == "__main__":
    unittest.main()
