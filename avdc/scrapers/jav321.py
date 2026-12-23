"""Jav321 scraper plugin."""

from __future__ import annotations

import re

from avdc.models import MovieMetadata
from avdc.scrapers.base import (
    BaseScraper,
    ensure_absolute_url,
    extract_year,
    parse_html,
    xpath_first,
    xpath_list,
)


class Jav321Scraper(BaseScraper):
    name = "jav321"

    def _scrape_impl(
        self,
        number: str,
        *,
        appoint_url: str = "",
        is_uncensored: bool = False,
        is_western: bool = False,
    ) -> MovieMetadata:
        base = self.domains.jav321.rstrip("/")
        if appoint_url:
            html = self.http.get_text(appoint_url)
            detail_url = appoint_url
        else:
            html = self.http.post_text(f"{base}/search", data={"sn": number})
            detail_url = f"{base}/search"

        tree = parse_html(html)
        title = xpath_first(tree, "//div[@class='panel-heading']/h3/text()")
        if not title:
            return MovieMetadata(source=self.name)

        canonical = xpath_first(tree, '//a[contains(text(),"简体中文")]/@href')
        if canonical:
            detail_url = ensure_absolute_url(base, canonical)

        parsed_num = xpath_first(tree, '//b[contains(text(),"品番")]/following-sibling::text()[1]') or number
        parsed_num = parsed_num.lstrip(": ").strip().upper()
        release = xpath_first(tree, '//b[contains(text(),"配信開始日")]/following-sibling::text()[1]').lstrip(": ").strip()
        runtime = re.sub(
            r"[^\d]",
            "",
            xpath_first(tree, '//b[contains(text(),"収録時間")]/following-sibling::text()[1]'),
        )
        studio = xpath_first(tree, '//b[contains(text(),"メーカー")]/following-sibling::a[1]/text()')
        series = xpath_first(tree, '//b[contains(text(),"シリーズ")]/following-sibling::a[1]/text()')
        actors = xpath_list(tree, '//b[contains(text(),"出演者")]/following-sibling::a/text()')
        tags = xpath_list(tree, '//b[contains(text(),"ジャンル")]/following-sibling::a/text()')
        cover = ensure_absolute_url(
            base,
            xpath_first(tree, "//div[@class='col-md-3']//img[@class='img-responsive']/@src")
            or xpath_first(tree, "//*[@id='vjs_sample_player']/@poster"),
        )
        cover_small = ensure_absolute_url(
            base,
            xpath_first(tree, "//div[@class='panel-body']//div[@class='col-md-3']/img/@src"),
        )
        outline = xpath_first(tree, "//div[@class='panel-body']/div[@class='row'][3]/div/text()")
        extrafanart = [
            ensure_absolute_url(base, u)
            for u in xpath_list(tree, "//div[@class='col-md-3']//a/img[@class='img-responsive']/@src")
        ]

        return MovieMetadata(
            number=parsed_num,
            title=title,
            studio=studio,
            year=extract_year(release),
            release=release,
            runtime=runtime,
            series=series,
            outline=outline,
            actors=actors,
            actor_photo={a: "" for a in actors},
            tags=tags,
            cover=cover,
            cover_small=cover_small,
            extrafanart=extrafanart,
            imagecut=3 if is_uncensored else 1,
            website=detail_url,
            is_uncensored=is_uncensored,
        )
