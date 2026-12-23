"""Modern HTTP client with per-site cookies, rate limiting, and optional curl_cffi TLS backend."""

from __future__ import annotations

import importlib
import inspect
import threading
import time
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Callable
from urllib.parse import urlparse

import httpx

from avdc.models import (
    AppConfig,
    CookieConfig,
    DomainConfig,
    HttpBackendConfig,
    ProxyConfig,
    RateLimitConfig,
)

DEFAULT_USER_AGENT = (
    "Mozilla/5.0 (Windows NT 10.0; Win64; x64) "
    "AppleWebKit/537.36 (KHTML, like Gecko) "
    "Chrome/131.0.0.0 Safari/537.36"
)


class HttpError(RuntimeError):
    """Raised when an HTTP request exhausts all retries."""


class DomainRateLimiter:
    """Thread-safe minimum-interval rate limiter keyed by site or hostname."""

    def __init__(
        self,
        config: RateLimitConfig | None = None,
        *,
        clock: Callable[[], float] = time.monotonic,
        sleeper: Callable[[float], None] = time.sleep,
    ) -> None:
        self.config = config or RateLimitConfig()
        self._clock = clock
        self._sleeper = sleeper
        self._lock = threading.Lock()
        self._last_request: dict[str, float] = {}

    def acquire(self, key: str, *, site: str | None = None) -> float:
        """Wait if needed to satisfy the minimum interval for `site`/`key`.

        Returns the number of seconds slept (0.0 if no wait was needed).
        """
        interval = self.config.interval_for(site)
        if interval <= 0.0:
            return 0.0

        bucket = (site or key or "default").lower()
        with self._lock:
            now = self._clock()
            last = self._last_request.get(bucket)
            wait = 0.0
            if last is not None:
                elapsed = now - last
                if elapsed < interval:
                    wait = interval - elapsed
            if wait > 0.0:
                self._sleeper(wait)
                self._last_request[bucket] = self._clock()
            else:
                self._last_request[bucket] = now
            return wait


@dataclass
class HttpResponse:
    """Backend-agnostic HTTP response wrapper (works for both httpx and curl_cffi)."""

    status_code: int
    content: bytes
    text: str
    headers: dict[str, str]
    encoding: str | None = "utf-8"
    _raw: Any = None

    def json(self) -> Any:
        if self._raw is not None and hasattr(self._raw, "json"):
            return self._raw.json()
        import json

        return json.loads(self.text)

    def raise_for_status(self) -> None:
        if self.status_code >= 400:
            raise HttpError(f"HTTP {self.status_code}")


def _build_httpx_client(
    proxy_url: str | None,
    timeout: float,
    headers: dict[str, str],
    transport: httpx.BaseTransport | None = None,
) -> httpx.Client:
    kwargs: dict[str, Any] = {
        "headers": headers,
        "timeout": httpx.Timeout(timeout),
        "follow_redirects": True,
    }
    if transport is not None:
        kwargs["transport"] = transport
    elif proxy_url:
        sig = inspect.signature(httpx.Client.__init__)
        if "proxy" in sig.parameters:
            kwargs["proxy"] = proxy_url
        else:
            kwargs["proxies"] = proxy_url
    return httpx.Client(**kwargs)


def _try_build_curl_cffi_session(
    impersonate: str,
    proxy_url: str | None,
    timeout: float,
    headers: dict[str, str],
) -> Any | None:
    try:
        curl_requests = importlib.import_module("curl_cffi.requests")
    except ImportError:
        return None
    session_cls = getattr(curl_requests, "Session", None)
    if session_cls is None:
        return None
    kwargs: dict[str, Any] = {
        "impersonate": impersonate,
        "headers": headers,
        "timeout": timeout,
    }
    if proxy_url:
        kwargs["proxies"] = {"http": proxy_url, "https": proxy_url}
    return session_cls(**kwargs)


class HttpClient:
    """Reusable HTTP client with per-site cookies, rate limiting, retry, and optional curl_cffi TLS backend."""

    def __init__(
        self,
        proxy_config: ProxyConfig | None = None,
        *,
        http_config: HttpBackendConfig | None = None,
        rate_limit_config: RateLimitConfig | None = None,
        cookie_config: CookieConfig | None = None,
        domains: DomainConfig | None = None,
        user_agent: str = DEFAULT_USER_AGENT,
        transport: httpx.BaseTransport | None = None,
        backoff_base: float = 0.5,
        clock: Callable[[], float] = time.monotonic,
        sleeper: Callable[[float], None] = time.sleep,
    ) -> None:
        self.proxy_config = proxy_config or ProxyConfig()
        self.http_config = http_config or HttpBackendConfig()
        self.cookie_config = cookie_config or CookieConfig()
        self.domains = domains or DomainConfig()
        self.backoff_base = backoff_base
        self._sleeper = sleeper

        # When a MockTransport is injected (tests) and no explicit rate_limit_config was passed,
        # default to zero wait so unit tests stay instantaneous.
        if rate_limit_config is None and transport is not None:
            effective_rl = RateLimitConfig(
                default=0.0,
                javdb=0.0,
                javbus=0.0,
                jav321=0.0,
                dmm=0.0,
                mgstage=0.0,
                avsox=0.0,
                xcity=0.0,
            )
        else:
            effective_rl = rate_limit_config or RateLimitConfig()
        self.rate_limiter = DomainRateLimiter(effective_rl, clock=clock, sleeper=sleeper)

        self._host_to_site = self._build_host_index(self.domains)
        self._headers = {
            "User-Agent": user_agent,
            "Accept-Language": "zh-CN,zh;q=0.9,ja;q=0.8,en;q=0.7",
        }
        proxy_url = self.proxy_config.to_httpx_proxy()
        timeout_sec = float(self.proxy_config.timeout)

        self._curl_session: Any | None = None
        self._httpx_client: httpx.Client | None = None
        self.active_backend: str = "httpx"

        want_backend = self.http_config.backend
        if transport is not None:
            # Explicit httpx transport always uses httpx backend
            self._httpx_client = _build_httpx_client(proxy_url, timeout_sec, self._headers, transport=transport)
            self.active_backend = "httpx"
        elif want_backend == "curl_cffi":
            session = _try_build_curl_cffi_session(
                self.http_config.impersonate, proxy_url, timeout_sec, self._headers
            )
            if session is None:
                raise RuntimeError(
                    "HTTP backend 'curl_cffi' requested, but curl_cffi is not installed. "
                    "Install it with: pip install 'avdc[tls]' (or set backend = httpx in config.ini)."
                )
            self._curl_session = session
            self.active_backend = "curl_cffi"
        elif want_backend == "auto":
            session = _try_build_curl_cffi_session(
                self.http_config.impersonate, proxy_url, timeout_sec, self._headers
            )
            if session is not None:
                self._curl_session = session
                self.active_backend = "curl_cffi"
            else:
                self._httpx_client = _build_httpx_client(proxy_url, timeout_sec, self._headers)
                self.active_backend = "httpx"
        else:
            self._httpx_client = _build_httpx_client(proxy_url, timeout_sec, self._headers)
            self.active_backend = "httpx"

    @classmethod
    def from_config(
        cls,
        config: AppConfig,
        *,
        transport: httpx.BaseTransport | None = None,
        backoff_base: float = 0.5,
        clock: Callable[[], float] = time.monotonic,
        sleeper: Callable[[float], None] = time.sleep,
    ) -> HttpClient:
        """Construct an HttpClient wired to all network sections of AppConfig."""
        return cls(
            proxy_config=config.proxy,
            http_config=config.http,
            rate_limit_config=config.rate_limit,
            cookie_config=config.cookies,
            domains=config.domains,
            transport=transport,
            backoff_base=backoff_base,
            clock=clock,
            sleeper=sleeper,
        )

    @staticmethod
    def _build_host_index(domains: DomainConfig) -> dict[str, str]:
        index: dict[str, str] = {}
        for field_name, raw_url in domains.model_dump().items():
            site = "javbus" if field_name == "javbus_us" else field_name
            host = (urlparse(raw_url).hostname or "").lower()
            if host:
                index[host] = site
                if host.startswith("www."):
                    index[host[4:]] = site
        return index

    def resolve_site(self, url: str, site: str | None = None) -> tuple[str | None, str]:
        """Resolve `(site_name, hostname)` for cookie injection and rate limiting."""
        host = (urlparse(url).hostname or "").lower()
        if site:
            return site.lower(), host
        if host in self._host_to_site:
            return self._host_to_site[host], host
        for domain_host, mapped_site in self._host_to_site.items():
            if host.endswith("." + domain_host):
                return mapped_site, host
        return None, host

    def _merge_cookies(self, site: str | None, extra: dict[str, str] | None) -> dict[str, str] | None:
        merged = self.cookie_config.for_site(site)
        if extra:
            merged.update(extra)
        return merged or None

    def close(self) -> None:
        if self._httpx_client is not None:
            self._httpx_client.close()
        if self._curl_session is not None and hasattr(self._curl_session, "close"):
            self._curl_session.close()

    def __enter__(self) -> HttpClient:
        return self

    def __exit__(self, *args: object) -> None:
        self.close()

    def _execute_once(
        self,
        method: str,
        url: str,
        *,
        cookies: dict[str, str] | None,
        headers: dict[str, str] | None,
        data: Any,
        params: dict[str, Any] | None,
        encoding: str | None,
    ) -> HttpResponse:
        if self._curl_session is not None:
            resp = self._curl_session.request(
                method=method,
                url=url,
                cookies=cookies,
                headers=headers,
                data=data,
                params=params,
                timeout=float(self.proxy_config.timeout),
            )
            if encoding and hasattr(resp, "encoding"):
                resp.encoding = encoding
            status = int(getattr(resp, "status_code", 200))
            content = bytes(getattr(resp, "content", b""))
            text = str(getattr(resp, "text", content.decode(encoding or "utf-8", errors="replace")))
            resp_headers = dict(getattr(resp, "headers", {}))
            wrapped = HttpResponse(
                status_code=status,
                content=content,
                text=text,
                headers=resp_headers,
                encoding=encoding,
                _raw=resp,
            )
            wrapped.raise_for_status()
            return wrapped

        assert self._httpx_client is not None
        resp = self._httpx_client.request(
            method=method,
            url=url,
            cookies=cookies,
            headers=headers,
            data=data,
            params=params,
        )
        if encoding:
            resp.encoding = encoding
        resp.raise_for_status()
        return HttpResponse(
            status_code=resp.status_code,
            content=resp.content,
            text=resp.text,
            headers=dict(resp.headers),
            encoding=resp.encoding,
            _raw=resp,
        )

    def request(
        self,
        method: str,
        url: str,
        *,
        cookies: dict[str, str] | None = None,
        headers: dict[str, str] | None = None,
        data: Any = None,
        params: dict[str, Any] | None = None,
        site: str | None = None,
        encoding: str | None = None,
    ) -> HttpResponse:
        resolved_site, host = self.resolve_site(url, site=site)
        merged_cookies = self._merge_cookies(resolved_site, cookies)

        last_exc: Exception | None = None
        retries = max(1, self.proxy_config.retry)
        for attempt in range(retries):
            self.rate_limiter.acquire(host, site=resolved_site)
            try:
                return self._execute_once(
                    method=method,
                    url=url,
                    cookies=merged_cookies,
                    headers=headers,
                    data=data,
                    params=params,
                    encoding=encoding,
                )
            except (httpx.HTTPError, HttpError, OSError, RuntimeError) as exc:
                last_exc = exc
                if attempt + 1 < retries and self.backoff_base > 0:
                    self._sleeper(self.backoff_base * (2**attempt))
        raise HttpError(f"Request {method} {url} failed after {retries} attempts: {last_exc}") from last_exc

    def get_text(
        self,
        url: str,
        *,
        cookies: dict[str, str] | None = None,
        headers: dict[str, str] | None = None,
        params: dict[str, Any] | None = None,
        site: str | None = None,
        encoding: str | None = "utf-8",
    ) -> str:
        resp = self.request(
            "GET",
            url,
            cookies=cookies,
            headers=headers,
            params=params,
            site=site,
            encoding=encoding,
        )
        return resp.text

    def post_text(
        self,
        url: str,
        data: dict[str, Any],
        *,
        cookies: dict[str, str] | None = None,
        headers: dict[str, str] | None = None,
        site: str | None = None,
        encoding: str | None = "utf-8",
    ) -> str:
        resp = self.request(
            "POST",
            url,
            data=data,
            cookies=cookies,
            headers=headers,
            site=site,
            encoding=encoding,
        )
        return resp.text

    def download_file(
        self,
        url: str,
        destination: str | Path,
        *,
        headers: dict[str, str] | None = None,
        site: str | None = None,
    ) -> Path:
        dest = Path(destination)
        dest.parent.mkdir(parents=True, exist_ok=True)
        resp = self.request("GET", url, headers=headers, site=site)
        dest.write_bytes(resp.content)
        return dest
