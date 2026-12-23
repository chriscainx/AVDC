"""Base scraper abstraction and clean HTML/XPath extraction helpers."""

from __future__ import annotations

import re
from abc import ABC, abstractmethod
from urllib.parse import urljoin

from lxml import etree

from avdc.http_client import HttpClient, HttpError
from avdc.models import DomainConfig, MovieMetadata

_RE_YEAR = re.compile(r"\b(\d{4})\b")


def parse_html(html_text: str) -> etree._Element:
    """Parse raw HTML into an lxml element tree."""
    return etree.fromstring(html_text, etree.HTMLParser())


def xpath_first(tree: etree._Element, expr: str, default: str = "") -> str:
    """Return the first stripped text/attribute match for an XPath expression."""
    matches = tree.xpath(expr)
    if not matches:
        return default
    for item in matches:
        text = str(item).strip()
        if text:
            return text
    return default


def xpath_list(tree: etree._Element, expr: str) -> list[str]:
    """Return all non-empty stripped strings matched by an XPath expression."""
    matches = tree.xpath(expr)
    seen: set[str] = set()
    results: list[str] = []
    for item in matches:
        text = str(item).strip()
        if text and text not in seen:
            seen.add(text)
            results.append(text)
    return results


def extract_year(release: str) -> str:
    """Extract 4-digit year from a release date string."""
    match = _RE_YEAR.search(release)
    return match.group(1) if match else ""


def ensure_absolute_url(base_url: str, url: str) -> str:
    """Resolve relative or protocol-relative URLs against base_url."""
    cleaned = url.strip()
    if not cleaned:
        return ""
    if cleaned.startswith("//"):
        return "https:" + cleaned
    return urljoin(base_url.rstrip("/") + "/", cleaned)


class BaseScraper(ABC):
    """Abstract base class for all metadata site scrapers."""

    name: str = ""

    def __init__(self, http_client: HttpClient, domains: DomainConfig | None = None) -> None:
        self.http = http_client
        self.domains = domains or DomainConfig()

    def scrape(
        self,
        number: str,
        *,
        appoint_url: str = "",
        is_uncensored: bool = False,
        is_western: bool = False,
    ) -> MovieMetadata:
        """Safely execute scraping, returning an empty MovieMetadata on failure."""
        try:
            meta = self._scrape_impl(
                number,
                appoint_url=appoint_url,
                is_uncensored=is_uncensored,
                is_western=is_western,
            )
            meta.source = self.name
            return meta
        except HttpError:
            return MovieMetadata(source=self.name, website="timeout")
        except Exception:
            return MovieMetadata(source=self.name)

    @abstractmethod
    def _scrape_impl(
        self,
        number: str,
        *,
        appoint_url: str = "",
        is_uncensored: bool = False,
        is_western: bool = False,
    ) -> MovieMetadata:
        """Site-specific scraping implementation."""
