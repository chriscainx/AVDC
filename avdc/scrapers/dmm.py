"""DMM / FANZA scraper plugin."""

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

_DMM_DETAIL_PATHS = (
    "/digital/videoa/-/detail/=/cid={cid}/",
    "/mono/dvd/-/detail/=/cid={cid}/",
    "/digital/anime/-/detail/=/cid={cid}/",
    "/mono/anime/-/detail/=/cid={cid}/",
    "/digital/videoc/-/detail/=/cid={cid}/",
    "/digital/nikkatsu/-/detail/=/cid={cid}/",
    "/rental/-/detail/=/cid={cid}/",
)


class DmmScraper(BaseScraper):
    name = "dmm"

    def _fetch_detail(self, base: str, cid: str, appoint_url: str) -> tuple[str, str]:
        cookies = {"age_check_done": "1"}
        if appoint_url:
            return appoint_url, self.http.get_text(appoint_url, cookies=cookies)
        for template in _DMM_DETAIL_PATHS:
            url = base + template.format(cid=cid.lower())
            try:
                html = self.http.get_text(url, cookies=cookies)
                if "title" in html and "404 Not Found" not in html:
                    tree = parse_html(html)
                    if xpath_first(tree, '//*[starts-with(@id, "title")]/text()'):
                        return url, html
            except Exception:
                continue
        return "", ""

    def _scrape_impl(
        self,
        number: str,
        *,
        appoint_url: str = "",
        is_uncensored: bool = False,
        is_western: bool = False,
    ) -> MovieMetadata:
        base = self.domains.dmm.rstrip("/")
        cid = number.replace("-", "").lower()
        detail_url, html = self._fetch_detail(base, cid, appoint_url)
        if not html:
            return MovieMetadata(source=self.name)

        tree = parse_html(html)
        title = xpath_first(tree, '//*[starts-with(@id, "title")]/text()')
        parsed_num = (
            xpath_first(tree, "//td[contains(text(),'品番')]/following-sibling::td[1]/text()") or number
        )
        release = (
            xpath_first(tree, "//td[contains(text(),'配信開始日')]/following-sibling::td[1]/text()")
            or xpath_first(tree, "//td[contains(text(),'発売日')]/following-sibling::td[1]/text()")
            or xpath_first(tree, "//td[contains(text(),'貸出開始日')]/following-sibling::td[1]/text()")
        ).replace("/", "-")
        runtime_raw = xpath_first(tree, "//td[contains(text(),'収録時間')]/following-sibling::td[1]/text()")
        runtime = re.sub(r"[^\d]", "", runtime_raw)
        studio = xpath_first(tree, "//td[contains(text(),'メーカー')]/following-sibling::td[1]//a/text()") or xpath_first(
            tree, "//td[contains(text(),'メーカー')]/following-sibling::td[1]/text()"
        )
        publisher = xpath_first(tree, "//td[contains(text(),'レーベル')]/following-sibling::td[1]//a/text()") or xpath_first(
            tree, "//td[contains(text(),'レーベル')]/following-sibling::td[1]/text()"
        )
        director = xpath_first(tree, "//td[contains(text(),'監督')]/following-sibling::td[1]//a/text()") or xpath_first(
            tree, "//td[contains(text(),'監督')]/following-sibling::td[1]/text()"
        )
        series = xpath_first(tree, "//td[contains(text(),'シリーズ')]/following-sibling::td[1]//a/text()") or xpath_first(
            tree, "//td[contains(text(),'シリーズ')]/following-sibling::td[1]/text()"
        )
        actors = xpath_list(tree, "//span[@id='performer']/a/text()")
        tags = xpath_list(tree, "//td[contains(text(),'ジャンル')]/following-sibling::td[1]//a/text()")
        cover = ensure_absolute_url(
            base,
            xpath_first(tree, f'//*[@id="{cid}"]/@href')
            or xpath_first(tree, "//div[@id='sample-video']//a/@href"),
        )
        outline = xpath_first(tree, "//div[@class='mg-b20 lh4']//p/text()") or xpath_first(
            tree, "//div[@class='mg-b20 lh4']/text()"
        )
        score = xpath_first(tree, "//p[@class='d-review__average']/strong/text()")
        extrafanart = [
            ensure_absolute_url(base, u.replace("-", "jp-", 1) if "jp-" not in u else u)
            for u in xpath_list(tree, "//div[@id='sample-image-block']//img/@src")
        ]

        return MovieMetadata(
            number=parsed_num,
            title=title,
            studio=studio,
            publisher=publisher,
            year=extract_year(release),
            release=release,
            runtime=runtime,
            director=director,
            series=series,
            outline=outline,
            score=score,
            actors=actors,
            actor_photo={a: "" for a in actors},
            tags=tags,
            cover=cover,
            extrafanart=extrafanart,
            imagecut=1,
            website=detail_url,
            is_uncensored=is_uncensored,
        )
