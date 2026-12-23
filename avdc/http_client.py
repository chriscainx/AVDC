"""Modern HTTP client with connection pooling, proxy support, and retry backoff."""

from __future__ import annotations

import inspect
import time
from pathlib import Path
from typing import Any

import httpx

from avdc.models import ProxyConfig

DEFAULT_USER_AGENT = (
    "Mozilla/5.0 (Windows NT 10.0; Win64; x64) "
    "AppleWebKit/537.36 (KHTML, like Gecko) "
    "Chrome/131.0.0.0 Safari/537.36"
)


class HttpError(RuntimeError):
    """Raised when an HTTP request exhausts all retries."""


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


class HttpClient:
    """Reusable HTTP client wrapping httpx.Client with retry and binary downloads."""

    def __init__(
        self,
        proxy_config: ProxyConfig | None = None,
        user_agent: str = DEFAULT_USER_AGENT,
        transport: httpx.BaseTransport | None = None,
        backoff_base: float = 0.5,
    ) -> None:
        self.proxy_config = proxy_config or ProxyConfig()
        self.backoff_base = backoff_base
        self._headers = {
            "User-Agent": user_agent,
            "Accept-Language": "zh-CN,zh;q=0.9,ja;q=0.8,en;q=0.7",
        }
        self._client = _build_httpx_client(
            proxy_url=self.proxy_config.to_httpx_proxy(),
            timeout=float(self.proxy_config.timeout),
            headers=self._headers,
            transport=transport,
        )

    def close(self) -> None:
        self._client.close()

    def __enter__(self) -> HttpClient:
        return self

    def __exit__(self, *args: object) -> None:
        self.close()

    def request(
        self,
        method: str,
        url: str,
        *,
        cookies: dict[str, str] | None = None,
        headers: dict[str, str] | None = None,
        data: dict[str, Any] | None = None,
        params: dict[str, Any] | None = None,
    ) -> httpx.Response:
        last_exc: Exception | None = None
        retries = max(1, self.proxy_config.retry)
        for attempt in range(retries):
            try:
                resp = self._client.request(
                    method=method,
                    url=url,
                    cookies=cookies,
                    headers=headers,
                    data=data,
                    params=params,
                )
                resp.raise_for_status()
                return resp
            except (httpx.HTTPError, OSError) as exc:
                last_exc = exc
                if attempt + 1 < retries and self.backoff_base > 0:
                    time.sleep(self.backoff_base * (2**attempt))
        raise HttpError(f"Request {method} {url} failed after {retries} attempts: {last_exc}") from last_exc

    def get_text(
        self,
        url: str,
        *,
        cookies: dict[str, str] | None = None,
        headers: dict[str, str] | None = None,
        params: dict[str, Any] | None = None,
        encoding: str | None = "utf-8",
    ) -> str:
        resp = self.request("GET", url, cookies=cookies, headers=headers, params=params)
        if encoding:
            resp.encoding = encoding
        return resp.text

    def post_text(
        self,
        url: str,
        data: dict[str, Any],
        *,
        cookies: dict[str, str] | None = None,
        headers: dict[str, str] | None = None,
        encoding: str | None = "utf-8",
    ) -> str:
        resp = self.request("POST", url, data=data, cookies=cookies, headers=headers)
        if encoding:
            resp.encoding = encoding
        return resp.text

    def download_file(
        self,
        url: str,
        destination: str | Path,
        *,
        headers: dict[str, str] | None = None,
    ) -> Path:
        dest = Path(destination)
        dest.parent.mkdir(parents=True, exist_ok=True)
        resp = self.request("GET", url, headers=headers)
        dest.write_bytes(resp.content)
        return dest
