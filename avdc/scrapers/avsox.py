"""AVSOX scraper plugin."""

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


class AvsoxScraper(BaseScraper):
    name = "avsox"

    def _find_detail_url(self, base: str, number: str) -> tuple[str, str]:
        html = self.http.get_text(f"{base}/cn/search/{quote(number)}")
        tree = parse_html(html)
        cards = tree.xpath("//div[@id='waterfall']/div/a[@class='movie-box']") or tree.xpath(
            "//div[@id='waterfall']/div/a"
        )
        target = number.upper()
        for card in cards:
            code = xpath_first(card, ".//date[1]/text()").upper()
            href = xpath_first(card, "./@href")
            if code == target or code.replace("_", "-") == target.replace("_", "-"):
                thumb = ensure_absolute_url(base, xpath_first(card, ".//img/@src"))
                return ensure_absolute_url(base, href), thumb
        return "", ""

    def _scrape_impl(
        self,
        number: str,
        *,
        appoint_url: str = "",
        is_uncensored: bool = False,
        is_western: bool = False,
    ) -> MovieMetadata:
        base = self.domains.avsox.rstrip("/")
        cover_small = ""
        if appoint_url:
            detail_url = appoint_url
        else:
            detail_url, cover_small = self._find_detail_url(base, number)
        if not detail_url:
            return MovieMetadata(source=self.name)

        html = self.http.get_text(detail_url)
        tree = parse_html(html)
        raw_title = xpath_first(tree, "//div[@class='container']/h3/text()") or xpath_first(tree, "//h3/text()")
        parsed_num = xpath_first(tree, '//span[contains(text(),"识别码")]/following-sibling::span[1]/text()') or number
        title = raw_title.replace(parsed_num, "").strip() if raw_title else ""

        release = xpath_first(tree, '//span[contains(text(),"发行时间")]/../text()')
        runtime = re.sub(r"[^\d]", "", xpath_first(tree, '//span[contains(text(),"长度")]/../text()'))
        studio = xpath_first(tree, '//p[contains(text(),"制作商")]/following-sibling::p[1]/a/text()')
        series = xpath_first(tree, '//p[contains(text(),"系列")]/following-sibling::p[1]/a/text()')
        actors = xpath_list(tree, "//div[@id='avatar-waterfall']//span/text()")
        actor_photo: dict[str, str] = {}
        for box in tree.xpath("//div[@id='avatar-waterfall']//a[@class='avatar-box']"):
            name = xpath_first(box, ".//span/text()")
            img = ensure_absolute_url(base, xpath_first(box, ".//img/@src"))
            if name:
                actor_photo[name] = img
        tags = xpath_list(tree, "//span[@class='genre']/a/text()")
        cover = ensure_absolute_url(base, xpath_first(tree, "//a[@class='bigImage']/@href") or xpath_first(tree, "//a[@class='bigImage']/img/@src"))

        return MovieMetadata(
            number=parsed_num,
            title=title,
            studio=studio,
            year=extract_year(release),
            release=release,
            runtime=runtime,
            series=series,
            actors=actors,
            actor_photo=actor_photo or {a: "" for a in actors},
            tags=tags,
            cover=cover,
            cover_small=cover_small,
            imagecut=3,
            website=detail_url,
            is_uncensored=True,
        )
