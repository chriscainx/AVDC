"""XCity scraper plugin."""

from __future__ import annotations

import re
from urllib.parse import quote

from avdc.models import MovieMetadata
from avdc.scrapers.base import (
    BaseScraper,
    ensure_absolute_url,
    extract_year,
    parse_html,
    xpath_first,
    xpath_list,
)


class XcityScraper(BaseScraper):
    name = "xcity"

    def _find_detail(self, base: str, number: str) -> tuple[str, str]:
        html = self.http.get_text(f"{base}/result_published/?q={quote(number.replace('-', ''))}")
        tree = parse_html(html)
        links = xpath_list(tree, "//div[@id='searchResult']//table[@class='resultList']//a/@href")
        target = number.replace("-", "").upper()
        for href in links:
            detail_url = ensure_absolute_url(base, href)
            detail_html = self.http.get_text(detail_url)
            detail_tree = parse_html(detail_html)
            hinban = xpath_first(detail_tree, "//span[@id='hinban']/text()").replace("-", "").upper()
            if hinban == target:
                return detail_url, detail_html
        return "", ""

    def _scrape_impl(
        self,
        number: str,
        *,
        appoint_url: str = "",
        is_uncensored: bool = False,
        is_western: bool = False,
    ) -> MovieMetadata:
        base = self.domains.xcity.rstrip("/")
        if appoint_url:
            detail_url = appoint_url
            html = self.http.get_text(appoint_url)
        else:
            detail_url, html = self._find_detail(base, number)
        if not html:
            return MovieMetadata(source=self.name)

        tree = parse_html(html)
        title = xpath_first(tree, "//span[@id='program_detail_title']/text()")
        if not title:
            return MovieMetadata(source=self.name)

        parsed_num = xpath_first(tree, "//span[@id='hinban']/text()") or number
        release_raw = xpath_first(tree, "//span[contains(text(),'発売日')]/parent::li/text()")
        release_match = re.search(r"(\d{4}/\d{2}/\d{2})", release_raw)
        release = release_match.group(1).replace("/", "-") if release_match else ""
        runtime_raw = xpath_first(tree, "//span[contains(text(),'収録時間')]/parent::li/text()")
        runtime = re.sub(r"[^\d]", "", runtime_raw)
        studio = xpath_first(tree, "//span[@id='program_detail_maker_name']/text()")
        series = xpath_first(tree, "//span[contains(text(),'シリーズ')]/following-sibling::a/span/text()")
        director = xpath_first(tree, "//span[@id='program_detail_director']/text()")
        actors = xpath_list(tree, "//li[@class='credit-links']/a/text()")
        tags = xpath_list(tree, "//a[@class='genre']/text()")
        cover = ensure_absolute_url(base, xpath_first(tree, "//div[@class='photo']/p[@class='tn']/a/@href"))
        outline = xpath_first(tree, "//p[@class='lead']/text()")
        extrafanart = [
            ensure_absolute_url(base, u)
            for u in xpath_list(tree, "//div[@id='sample_images']//a/@href")
        ]

        return MovieMetadata(
            number=parsed_num,
            title=title,
            studio=studio,
            year=extract_year(release),
            release=release,
            runtime=runtime,
            director=director,
            series=series,
            outline=outline,
            actors=actors,
            actor_photo={a: "" for a in actors},
            tags=tags,
            cover=cover,
            extrafanart=extrafanart,
            imagecut=1,
            website=detail_url,
            is_uncensored=is_uncensored,
        )
