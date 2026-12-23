"""JavDB scraper plugin."""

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

_RE_SCORE = re.compile(r"([0-9]+(?:\.[0-9]+)?)")


class JavDBScraper(BaseScraper):
    name = "javdb"

    def _find_detail_url(self, base: str, number: str) -> tuple[str, str]:
        search_url = f"{base}/search?q={quote(number)}&f=all"
        html = self.http.get_text(search_url).replace("\xa0", " ")
        tree = parse_html(html)
        items = tree.xpath("//div[contains(@class,'movie-list')]//a[@class='box']") or tree.xpath(
            "//*[@id='videos']//a[@class='box']"
        )
        target = number.upper()
        for item in items:
            uid = xpath_first(item, ".//div[contains(@class,'video-title')]/strong/text()") or xpath_first(
                item, ".//div[@class='uid']/text()"
            )
            href = xpath_first(item, "./@href")
            if uid.upper() == target or target in uid.upper():
                thumb = ensure_absolute_url(
                    base,
                    xpath_first(item, ".//img/@data-src") or xpath_first(item, ".//img/@src"),
                )
                return ensure_absolute_url(base, href), thumb
        if items:
            href = xpath_first(items[0], "./@href")
            thumb = ensure_absolute_url(
                base,
                xpath_first(items[0], ".//img/@data-src") or xpath_first(items[0], ".//img/@src"),
            )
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
        base = self.domains.javdb.rstrip("/")
        cover_small = ""
        if appoint_url:
            detail_url = appoint_url
        else:
            detail_url, cover_small = self._find_detail_url(base, number)
        if not detail_url:
            return MovieMetadata(source=self.name)

        sep = "&" if "?" in detail_url else "?"
        html = self.http.get_text(f"{detail_url}{sep}locale=zh").replace("\xa0", " ")
        tree = parse_html(html)

        title = (
            xpath_first(tree, "//h2[contains(@class,'title')]//strong[@class='current-title']/text()")
            or xpath_first(tree, "//h2[contains(@class,'title')]/strong/text()")
            or xpath_first(tree, "/html/body/section/div/h2/strong/text()")
        )
        parsed_number = (
            xpath_first(tree, '//strong[contains(text(),"番號")]/../span/text()')
            or xpath_first(tree, '//strong[contains(text(),"ID:")]/../span/text()')
            or number
        )
        if parsed_number and title.startswith(parsed_number):
            title = title[len(parsed_number) :].strip()

        release = xpath_first(tree, '//strong[contains(text(),"日期")]/../span/text()') or xpath_first(
            tree, '//strong[contains(text(),"Released Date")]/../span/text()'
        )
        runtime = (
            xpath_first(tree, '//strong[contains(text(),"時長")]/../span/text()')
            or xpath_first(tree, '//strong[contains(text(),"Duration")]/../span/text()')
        )
        runtime = re.sub(r"[^\d]", "", runtime)
        studio = xpath_first(tree, '//strong[contains(text(),"片商")]/../span/a/text()') or xpath_first(
            tree, '//strong[contains(text(),"Maker")]/../span/a/text()'
        )
        publisher = xpath_first(tree, '//strong[contains(text(),"發行")]/../span/a/text()') or xpath_first(
            tree, '//strong[contains(text(),"Publisher")]/../span/a/text()'
        )
        director = xpath_first(tree, '//strong[contains(text(),"導演")]/../span/a/text()') or xpath_first(
            tree, '//strong[contains(text(),"Director")]/../span/a/text()'
        )
        series = xpath_first(tree, '//strong[contains(text(),"系列")]/../span/a/text()') or xpath_first(
            tree, '//strong[contains(text(),"Series")]/../span/a/text()'
        )
        actors = xpath_list(tree, '//strong[contains(text(),"演員")]/../span/a/text()') or xpath_list(
            tree, '//strong[contains(text(),"Actor")]/../span/a/text()'
        )
        tags = xpath_list(tree, '//strong[contains(text(),"類別")]/../span/a/text()') or xpath_list(
            tree, '//strong[contains(text(),"Tags")]/../span/a/text()'
        )
        cover = ensure_absolute_url(base, xpath_first(tree, "//img[@class='video-cover']/@src"))
        extrafanart = [
            ensure_absolute_url(base, u)
            for u in xpath_list(tree, "//div[contains(@class,'preview-images')]/a/@href")
        ]
        score_raw = xpath_first(tree, "//span[@class='score-label']/text()")
        score_match = _RE_SCORE.search(score_raw)
        score = score_match.group(1) if score_match else ""

        return MovieMetadata(
            number=parsed_number,
            title=title,
            studio=studio,
            publisher=publisher,
            year=extract_year(release),
            release=release,
            runtime=runtime,
            director=director,
            series=series,
            score=score,
            actors=actors,
            actor_photo={a: "" for a in actors},
            tags=tags,
            cover=cover,
            cover_small=cover_small,
            extrafanart=extrafanart,
            imagecut=3 if (is_uncensored or is_western or "FC2" in parsed_number.upper()) else 1,
            website=detail_url,
            is_uncensored=is_uncensored,
        )
