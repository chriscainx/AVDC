"""Scraper routing and fallback orchestration."""

from __future__ import annotations

import re

from avdc.http_client import HttpClient
from avdc.models import AppConfig, MovieMetadata
from avdc.number_parser import is_dmm_cid, is_uncensored, is_western_number
from avdc.scrapers.avsox import AvsoxScraper
from avdc.scrapers.base import BaseScraper
from avdc.scrapers.dmm import DmmScraper
from avdc.scrapers.jav321 import Jav321Scraper
from avdc.scrapers.javbus import JavBusScraper
from avdc.scrapers.javdb import JavDBScraper
from avdc.scrapers.mgstage import MgstageScraper
from avdc.scrapers.xcity import XcityScraper

_RE_AMATEUR_PREFIX = re.compile(r"^\d+[a-zA-Z]+-\d+$")
_RE_STD_SUFFIX = re.compile(r"[a-zA-Z]+-\d+")

SITE_CLASSES: dict[str, type[BaseScraper]] = {
    "mgstage": MgstageScraper,
    "javbus": JavBusScraper,
    "jav321": Jav321Scraper,
    "javdb": JavDBScraper,
    "avsox": AvsoxScraper,
    "xcity": XcityScraper,
    "dmm": DmmScraper,
}


class ScraperRouter:
    """Orchestrates single-site or multi-site fallback scraping cleanly."""

    def __init__(self, http_client: HttpClient, config: AppConfig) -> None:
        self.config = config
        self.scrapers: dict[str, BaseScraper] = {
            name: cls(http_client, config.domains) for name, cls in SITE_CLASSES.items()
        }

    def scrape(
        self,
        number: str,
        *,
        website: str = "all",
        appoint_url: str = "",
    ) -> MovieMetadata:
        site = (website or "all").strip().lower()
        uncensored = is_uncensored(number, self.config.uncensored.uncensored_prefix)
        western = is_western_number(number)
        dmm_cid = is_dmm_cid(number)

        # Single-site mode (fixes legacy mode != 7 DMM block bug & jav321 arg swap)
        if site != "all":
            scraper = self.scrapers.get(site)
            if scraper is None:
                return MovieMetadata()
            return scraper.scrape(
                number,
                appoint_url=appoint_url,
                is_uncensored=uncensored,
                is_western=western,
            )

        # Auto-routing order in "all" mode
        candidates: list[tuple[str, str]] = []
        if uncensored:
            candidates.append(("javbus", number))
            candidates.append(("javdb", number))
            if "HEYZO" in number.upper():
                candidates.append(("jav321", number))
            candidates.append(("avsox", number))
        elif _RE_AMATEUR_PREFIX.match(number) or "SIRO" in number.upper():
            candidates.append(("mgstage", number))
            short_match = _RE_STD_SUFFIX.search(number)
            fallback_num = short_match.group(0) if short_match else number
            candidates.extend([("jav321", fallback_num), ("javdb", fallback_num), ("javbus", fallback_num)])
        elif "FC2" in number.upper():
            candidates.append(("javdb", number))
        elif dmm_cid:
            candidates.append(("dmm", number))
        elif western:
            candidates.extend([("javdb", number), ("javbus", number)])
        else:
            candidates.extend(
                [
                    ("javbus", number),
                    ("jav321", number),
                    ("xcity", number),
                    ("javdb", number),
                    ("avsox", number),
                ]
            )

        last_meta = MovieMetadata()
        for site_name, query_num in candidates:
            meta = self.scrapers[site_name].scrape(
                query_num,
                appoint_url=appoint_url,
                is_uncensored=uncensored,
                is_western=western,
            )
            if meta.is_valid:
                return meta
            last_meta = meta
        return last_meta
