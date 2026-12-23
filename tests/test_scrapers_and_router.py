"""Fixture-based unit tests for all 7 site scrapers and ScraperRouter."""

from __future__ import annotations

import unittest

import httpx

from avdc.http_client import HttpClient
from avdc.models import AppConfig, ProxyConfig
from avdc.scrapers.router import ScraperRouter

FIXTURES = {
    "javbus_search": """
        <html><div id="waterfall">
            <a class="movie-box" href="/SSNI-644">
                <img src="/pics/thumb/ssni644.jpg"/>
                <date>SSNI-644</date>
            </a>
        </div></html>
    """,
    "javbus_detail": """
        <html>
        <div class="container"><h3>SSNI-644 Sample JavBus Title</h3></div>
        <a class="bigImage" href="/pics/cover/ssni644_b.jpg"></a>
        <p><span>識別碼:</span><span>SSNI-644</span></p>
        <p><span>發行日期:</span> 2020-01-19</p>
        <p><span>長度:</span> 120分鐘</p>
        <p><span>製作商:</span><a href="#">S1</a></p>
        <p><span>發行商:</span><a href="#">S1 NO.1</a></p>
        <p><span>導演:</span><a href="#">DirA</a></p>
        <p><span>系列:</span><a href="#">SeriesA</a></p>
        <div class="star-name"><a href="#">ActorA</a></div>
        <a class="avatar-box"><img src="/pics/actress/a.jpg"/><span>ActorA</span></a>
        <span class="genre"><label><a href="#">Tag1</a></label></span>
        <div id="sample-waterfall"><a class="sample-box" href="/pics/sample/1.jpg"></a></div>
        </html>
    """,
    "javdb_search": """
        <html><div class="movie-list">
            <a class="box" href="/v/abc123">
                <img data-src="https://img.javdb.test/small.jpg"/>
                <div class="video-title"><strong>FC2-123456</strong></div>
            </a>
        </div></html>
    """,
    "javdb_detail": """
        <html>
        <h2 class="title"><strong class="current-title">FC2-123456 Sample JavDB Title</strong></h2>
        <div><strong>番號:</strong><span>FC2-123456</span></div>
        <div><strong>日期:</strong><span>2024-03-10</span></div>
        <div><strong>時長:</strong><span>65 分鍾</span></div>
        <div><strong>片商:</strong><span><a>FC2Maker</a></span></div>
        <div><strong>演員:</strong><span><a>ActorDB</a></span></div>
        <div><strong>類別:</strong><span><a>Amateur</a></span></div>
        <span class="score-label">4.35分, 由100人評價</span>
        <img class="video-cover" src="https://img.javdb.test/cover.jpg"/>
        </html>
    """,
    "dmm_detail": """
        <html>
        <h1 id="title">Sample DMM Title</h1>
        <table>
            <tr><td>品番：</td><td>ssni00644</td></tr>
            <tr><td>配信開始日：</td><td>2020/01/19</td></tr>
            <tr><td>収録時間：</td><td>120分</td></tr>
            <tr><td>メーカー：</td><td><a>S1</a></td></tr>
            <tr><td>レーベル：</td><td><a>S1Label</a></td></tr>
            <tr><td>監督：</td><td><a>DmmDir</a></td></tr>
            <tr><td>シリーズ：</td><td><a>DmmSeries</a></td></tr>
            <tr><td>ジャンル：</td><td><a>Drama</a></td></tr>
        </table>
        <span id="performer"><a>ActorDMM</a></span>
        <a id="ssni00644" href="https://pics.dmm.co.jp/ssni00644pl.jpg"></a>
        <div class="mg-b20 lh4"><p>DMM Outline text</p></div>
        <p class="d-review__average"><strong>4.8</strong></p>
        </html>
    """,
    "jav321_detail": """
        <html>
        <div class="panel-heading"><h3>Jav321 Sample Title</h3></div>
        <div class="panel-body">
            <div class="row">
                <div class="col-md-3"><img class="img-responsive" src="//img.jav321.test/cover.jpg"/></div>
                <div class="col-md-9">
                    <b>品番</b>: ymdd-173<br/>
                    <b>配信開始日</b>: 2021-05-01<br/>
                    <b>収録時間</b>: 110 minutes<br/>
                    <b>メーカー</b>: <a>YMD</a><br/>
                    <b>出演者</b>: <a>Actor321</a><br/>
                    <b>ジャンル</b>: <a>Solo</a><br/>
                </div>
            </div>
            <div class="row"></div>
            <div class="row"><div>Jav321 Outline</div></div>
        </div>
        <a href="//www.jav321.com/video/ymdd00173">简体中文</a>
        </html>
    """,
    "mgstage_detail": """
        <html>
        <div id="center_column"><div><h1>MGStage Title</h1></div></div>
        <table>
            <tr><th>品番：</th><td>259LUXU-1111</td></tr>
            <tr><th>配信開始日：</th><td>2023/08/15</td></tr>
            <tr><th>収録時間：</th><td>75min</td></tr>
            <tr><th>メーカー：</th><td><a>LUXU</a></td></tr>
            <tr><th>出演：</th><td><a>ActorMGS</a></td></tr>
            <tr><th>ジャンル：</th><td><a>HD</a></td></tr>
        </table>
        <a id="EnlargeImage" href="https://image.mgstage.com/259luxu1111.jpg"></a>
        <dl id="introduction"><dd><p>MGS Outline</p></dd></dl>
        </html>
    """,
    "avsox_search": """
        <html><div id="waterfall"><div>
            <a class="movie-box" href="https://avsox.website/cn/movie/xyz">
                <img src="https://avsox.website/thumb.jpg"/>
                <date>032620_001</date>
            </a>
        </div></div></html>
    """,
    "avsox_detail": """
        <html>
        <div class="container"><h3>032620_001 AVSOX Uncensored Title</h3></div>
        <p><span>识别码:</span><span>032620_001</span></p>
        <p><span>发行时间:</span> 2020-03-26</p>
        <p><span>长度:</span> 55分钟</p>
        <p>制作商: </p><p><a>1Pondo</a></p>
        <a class="bigImage" href="https://avsox.website/big.jpg"></a>
        <div id="avatar-waterfall"><a class="avatar-box"><img src="https://avsox.website/a.jpg"/><span>ActorAVSOX</span></a></div>
        <span class="genre"><a>Uncensored</a></span>
        </html>
    """,
    "xcity_search": """
        <html><div id="searchResult"><table class="resultList">
            <tr><td><a href="/avod/detail/?id=147036">EMOT007</a></td></tr>
        </table></div></html>
    """,
    "xcity_detail": """
        <html>
        <span id="program_detail_title">XCity Title</span>
        <span id="hinban">EMOT007</span>
        <ul>
            <li><span>発売日</span>2022/09/01</li>
            <li><span>収録時間</span>95分</li>
        </ul>
        <span id="program_detail_maker_name">XMaker</span>
        <span id="program_detail_director">XDir</span>
        <li class="credit-links"><a>ActorX</a></li>
        <a class="genre">XTag</a>
        <div class="photo"><p class="tn"><a href="//xcity.jp/cover.jpg"></a></p></div>
        <p class="lead">XCity Outline</p>
        </html>
    """,
}


def _mock_handler(request: httpx.Request) -> httpx.Response:
    url = str(request.url)
    if "javbus.com/search" in url:
        return httpx.Response(200, text=FIXTURES["javbus_search"])
    if "javbus.com/SSNI-644" in url:
        return httpx.Response(200, text=FIXTURES["javbus_detail"])
    if "javdb.com/search" in url:
        return httpx.Response(200, text=FIXTURES["javdb_search"])
    if "javdb.com/v/abc123" in url:
        return httpx.Response(200, text=FIXTURES["javdb_detail"])
    if "dmm.co.jp/digital/videoa/-/detail/=/cid=ssni00644" in url:
        return httpx.Response(200, text=FIXTURES["dmm_detail"])
    if "jav321.com/search" in url:
        return httpx.Response(200, text=FIXTURES["jav321_detail"])
    if "mgstage.com/product/product_detail/259LUXU-1111" in url:
        return httpx.Response(200, text=FIXTURES["mgstage_detail"])
    if "avsox.website/cn/search" in url:
        return httpx.Response(200, text=FIXTURES["avsox_search"])
    if "avsox.website/cn/movie/xyz" in url:
        return httpx.Response(200, text=FIXTURES["avsox_detail"])
    if "xcity.jp/result_published" in url:
        return httpx.Response(200, text=FIXTURES["xcity_search"])
    if "xcity.jp/avod/detail/?id=147036" in url:
        return httpx.Response(200, text=FIXTURES["xcity_detail"])
    return httpx.Response(404, text="Not Found")


class TestScrapersAndRouter(unittest.TestCase):
    def setUp(self) -> None:
        self.cfg = AppConfig()
        self.client = HttpClient(
            ProxyConfig(retry=1),
            transport=httpx.MockTransport(_mock_handler),
            backoff_base=0.0,
        )
        self.router = ScraperRouter(self.client, self.cfg)

    def tearDown(self) -> None:
        self.client.close()

    def test_javbus_auto_route(self) -> None:
        meta = self.router.scrape("SSNI-644", website="all")
        self.assertTrue(meta.is_valid)
        self.assertEqual(meta.source, "javbus")
        self.assertEqual(meta.title, "Sample JavBus Title")
        self.assertEqual(meta.year, "2020")
        self.assertEqual(meta.actors, ["ActorA"])
        self.assertEqual(meta.cover, "https://www.javbus.com/pics/cover/ssni644_b.jpg")

    def test_javdb_fc2_route(self) -> None:
        meta = self.router.scrape("FC2-123456", website="all")
        self.assertTrue(meta.is_valid)
        self.assertEqual(meta.source, "javdb")
        self.assertEqual(meta.score, "4.35")
        self.assertEqual(meta.imagecut, 3)

    def test_dmm_single_site_not_blocked(self) -> None:
        # Regression for legacy bug where mode != 7 blocked DMM (mode == 8)
        meta = self.router.scrape("ssni00644", website="dmm")
        self.assertTrue(meta.is_valid)
        self.assertEqual(meta.source, "dmm")
        self.assertEqual(meta.outline, "DMM Outline text")
        self.assertEqual(meta.score, "4.8")

    def test_jav321_single_site_arg_order(self) -> None:
        # Regression for legacy swapped (isuncensored, appoint_url) bug
        meta = self.router.scrape("ymdd-173", website="jav321")
        self.assertTrue(meta.is_valid)
        self.assertEqual(meta.source, "jav321")
        self.assertEqual(meta.number, "YMDD-173")
        self.assertEqual(meta.website, "https://www.jav321.com/video/ymdd00173")

    def test_mgstage_amateur_route(self) -> None:
        meta = self.router.scrape("259LUXU-1111", website="all")
        self.assertTrue(meta.is_valid)
        self.assertEqual(meta.source, "mgstage")
        self.assertEqual(meta.studio, "LUXU")

    def test_avsox_uncensored_fallback(self) -> None:
        meta = self.router.scrape("032620_001", website="avsox")
        self.assertTrue(meta.is_valid)
        self.assertEqual(meta.source, "avsox")
        self.assertTrue(meta.is_uncensored)
        self.assertEqual(meta.imagecut, 3)

    def test_xcity_single_site(self) -> None:
        meta = self.router.scrape("EMOT007", website="xcity")
        self.assertTrue(meta.is_valid)
        self.assertEqual(meta.source, "xcity")
        self.assertEqual(meta.release, "2022-09-01")
        self.assertEqual(meta.cover, "https://xcity.jp/cover.jpg")


if __name__ == "__main__":
    unittest.main()
