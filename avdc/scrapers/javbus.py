"""JavBus scraper plugin (censored, uncensored, and Western releases)."""

from __future__ import annotations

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


class JavBusScraper(BaseScraper):
    name = "javbus"

    def _find_detail_url(self, base: str, number: str, *, is_uncensored: bool, is_western: bool) -> tuple[str, str]:
        if is_western:
            search_url = f"{base}/search/{quote(number)}"
            html = self.http.get_text(search_url)
            tree = parse_html(html)
            cards = tree.xpath("//div[@id='waterfall']//a[@class='movie-box']")
            target = number.replace(".", "-").upper()
            for card in cards:
                href = xpath_first(card, "./@href")
                code = xpath_first(card, ".//date[1]/text()").upper()
                if code == target or target in href.upper():
                    thumb = ensure_absolute_url(base, xpath_first(card, ".//img/@src"))
                    return ensure_absolute_url(base, href), thumb
            if cards:
                href = xpath_first(cards[0], "./@href")
                thumb = ensure_absolute_url(base, xpath_first(cards[0], ".//img/@src"))
                return ensure_absolute_url(base, href), thumb
            return "", ""

        # Try direct URL first for censored/uncensored, fall back to search
        search_path = "uncensored/search" if is_uncensored else "search"
        search_url = f"{base}/{search_path}/{quote(number)}&type=1"
        html = self.http.get_text(search_url)
        tree = parse_html(html)
        cards = tree.xpath("//div[@id='waterfall']//a[@class='movie-box']")
        target_upper = number.upper()
        for card in cards:
            code = xpath_first(card, ".//date[1]/text()").upper()
            href = xpath_first(card, "./@href")
            if code == target_upper or code.replace("_", "-") == target_upper.replace("_", "-"):
                thumb = ensure_absolute_url(base, xpath_first(card, ".//img/@src"))
                return ensure_absolute_url(base, href), thumb
        if cards:
            href = xpath_first(cards[0], "./@href")
            thumb = ensure_absolute_url(base, xpath_first(cards[0], ".//img/@src"))
            return ensure_absolute_url(base, href), thumb
        return f"{base}/{quote(number)}", ""

    def _scrape_impl(
        self,
        number: str,
        *,
        appoint_url: str = "",
        is_uncensored: bool = False,
        is_western: bool = False,
    ) -> MovieMetadata:
        base = (self.domains.javbus_us if is_western else self.domains.javbus).rstrip("/")
        cover_small = ""
        if appoint_url:
            detail_url = appoint_url
        else:
            detail_url, cover_small = self._find_detail_url(
                base, number, is_uncensored=is_uncensored, is_western=is_western
            )
        if not detail_url:
            return MovieMetadata(source=self.name)

        html = self.http.get_text(detail_url)
        tree = parse_html(html)

        raw_title = xpath_first(tree, "//div[@class='container']/h3/text()") or xpath_first(tree, "//h3/text()")
        parsed_number = xpath_first(tree, '//span[contains(text(),"識別碼")]/following-sibling::span[1]/text()') or number
        title = raw_title.replace(parsed_number, "").strip() if raw_title else ""

        release = xpath_first(tree, '//span[contains(text(),"發行日期")]/../text()')
        runtime = xpath_first(tree, '//span[contains(text(),"長度")]/../text()').replace("分鐘", "").strip()
        studio = xpath_first(tree, '//span[contains(text(),"製作商")]/following-sibling::a[1]/text()')
        publisher = xpath_first(tree, '//span[contains(text(),"發行商")]/following-sibling::a[1]/text()')
        director = xpath_first(tree, '//span[contains(text(),"導演")]/following-sibling::a[1]/text()')
        series = xpath_first(tree, '//span[contains(text(),"系列")]/following-sibling::a[1]/text()')
        cover = ensure_absolute_url(base, xpath_first(tree, "//a[@class='bigImage']/@href"))

        actors = xpath_list(tree, "//div[@class='star-name']/a/text()")
        actor_photo: dict[str, str] = {}
        for star_box in tree.xpath("//a[@class='avatar-box']"):
            name = xpath_first(star_box, ".//span/text()")
            img = ensure_absolute_url(base, xpath_first(star_box, ".//img/@src"))
            if name:
                actor_photo[name] = img
        for name in actors:
            actor_photo.setdefault(name, "")

        tags = xpath_list(tree, "//span[@class='genre']/label/a/text()")
        extrafanart = [
            ensure_absolute_url(base, u)
            for u in xpath_list(tree, "//div[@id='sample-waterfall']//a[@class='sample-box']/@href")
        ]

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
            actors=actors,
            actor_photo=actor_photo,
            tags=tags,
            cover=cover,
            cover_small=cover_small,
            extrafanart=extrafanart,
            imagecut=3 if (is_uncensored or is_western) else 1,
            website=detail_url,
            is_uncensored=is_uncensored,
        )
