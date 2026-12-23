"""MGStage scraper plugin."""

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


class MgstageScraper(BaseScraper):
    name = "mgstage"

    def _scrape_impl(
        self,
        number: str,
        *,
        appoint_url: str = "",
        is_uncensored: bool = False,
        is_western: bool = False,
    ) -> MovieMetadata:
        base = self.domains.mgstage.rstrip("/")
        detail_url = appoint_url or f"{base}/product/product_detail/{number.upper()}/"
        html = self.http.get_text(detail_url, cookies={"adc": "1"})
        tree = parse_html(html)

        title = xpath_first(tree, "//*[@id='center_column']/div[1]/h1/text()") or xpath_first(tree, "//h1/text()")
        if not title:
            return MovieMetadata(source=self.name)

        parsed_num = (
            xpath_first(tree, '//th[contains(text(),"品番")]/../td/text()') or number.upper()
        )
        release = xpath_first(tree, '//th[contains(text(),"配信開始日")]/../td/text()').replace("/", "-")
        runtime = re.sub(r"[^\d]", "", xpath_first(tree, '//th[contains(text(),"収録時間")]/../td/text()'))
        studio = xpath_first(tree, '//th[contains(text(),"メーカー")]/../td/a/text()') or xpath_first(
            tree, '//th[contains(text(),"メーカー")]/../td/text()'
        )
        publisher = xpath_first(tree, '//th[contains(text(),"レーベル")]/../td/a/text()') or xpath_first(
            tree, '//th[contains(text(),"レーベル")]/../td/text()'
        )
        series = xpath_first(tree, '//th[contains(text(),"シリーズ")]/../td/a/text()') or xpath_first(
            tree, '//th[contains(text(),"シリーズ")]/../td/text()'
        )
        actors = xpath_list(tree, '//th[contains(text(),"出演")]/../td/a/text()')
        tags = xpath_list(tree, '//th[contains(text(),"ジャンル")]/../td/a/text()')
        cover = ensure_absolute_url(
            base,
            xpath_first(tree, "//a[@id='EnlargeImage']/@href")
            or xpath_first(tree, "//*[@id='center_column']//h2/img/@src"),
        )
        outline = xpath_first(tree, "//*[@id='introduction']/dd/p[1]/text()")
        extrafanart = [
            ensure_absolute_url(base, u)
            for u in xpath_list(tree, "//dl[@id='sample-photo']//a[@class='sample_image']/@href")
        ]

        return MovieMetadata(
            number=parsed_num,
            title=title,
            studio=studio,
            publisher=publisher,
            year=extract_year(release),
            release=release,
            runtime=runtime,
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
