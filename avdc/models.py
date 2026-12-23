"""Typed configuration and metadata models for AVDC."""

from __future__ import annotations

from configparser import ConfigParser
from pathlib import Path
from typing import Literal

from pydantic import BaseModel, Field


def parse_cookie_string(raw: str) -> dict[str, str]:
    """Parse a browser-style `Cookie:` header string (`k1=v1; k2=v2`) into a dict."""
    cookies: dict[str, str] = {}
    if not raw:
        return cookies
    for part in raw.split(";"):
        item = part.strip()
        if not item or "=" not in item:
            continue
        key, value = item.split("=", 1)
        key = key.strip()
        value = value.strip()
        if key:
            cookies[key] = value
    return cookies


class CommonConfig(BaseModel):
    main_mode: int = 1  # 1 = scrape + organize, 2 = organize only
    failed_output_folder: str = "failed"
    success_output_folder: str = "JAV_output"
    failed_file_move: bool = True
    soft_link: bool = False
    show_poster: bool = True
    website: str = "all"


class ProxyConfig(BaseModel):
    type: Literal["no", "http", "socks5"] = "no"
    proxy: str = ""
    timeout: int = Field(default=10, ge=1, le=120)
    retry: int = Field(default=3, ge=1, le=10)

    def to_httpx_proxy(self) -> str | None:
        addr = self.proxy.strip()
        if not addr or self.type == "no":
            return None
        if "://" in addr:
            return addr
        if self.type == "socks5":
            # Use socks5h so DNS resolves through the proxy
            return f"socks5h://{addr}"
        return f"http://{addr}"


class HttpBackendConfig(BaseModel):
    backend: Literal["auto", "httpx", "curl_cffi"] = "auto"
    impersonate: str = "chrome124"


class RateLimitConfig(BaseModel):
    default: float = Field(default=0.5, ge=0.0)
    javdb: float = Field(default=3.0, ge=0.0)
    javbus: float = Field(default=1.0, ge=0.0)
    jav321: float = Field(default=0.5, ge=0.0)
    dmm: float = Field(default=0.5, ge=0.0)
    mgstage: float = Field(default=0.5, ge=0.0)
    avsox: float = Field(default=1.0, ge=0.0)
    xcity: float = Field(default=0.5, ge=0.0)

    def interval_for(self, site: str | None) -> float:
        if not site:
            return self.default
        return float(getattr(self, site.lower(), self.default))


class CookieConfig(BaseModel):
    javbus: str = ""
    javdb: str = ""
    dmm: str = "age_check_done=1"
    mgstage: str = "adc=1"
    jav321: str = ""
    avsox: str = ""
    xcity: str = ""

    def for_site(self, site: str | None) -> dict[str, str]:
        if not site:
            return {}
        raw = getattr(self, site.lower(), "")
        return parse_cookie_string(raw)

    def as_dict_map(self) -> dict[str, dict[str, str]]:
        return {
            site: parse_cookie_string(raw)
            for site, raw in self.model_dump().items()
            if raw.strip()
        }


class DomainConfig(BaseModel):
    javbus: str = "https://www.javbus.com"
    javbus_us: str = "https://www.javbus.one"
    javdb: str = "https://javdb.com"
    jav321: str = "https://www.jav321.com"
    avsox: str = "https://avsox.website"
    mgstage: str = "https://www.mgstage.com"
    dmm: str = "https://www.dmm.co.jp"
    xcity: str = "https://xcity.jp"


class NameRuleConfig(BaseModel):
    folder_name: str = "actor/number-title-release"
    naming_media: str = "number-title"
    naming_file: str = "number"


class MediaConfig(BaseModel):
    media_type: str = ".mp4|.avi|.rmvb|.wmv|.mov|.mkv|.flv|.ts|.webm"
    sub_type: str = ".smi|.srt|.idx|.sub|.sup|.psb|.ssa|.ass|.txt|.usf|.xss|.ssf|.rt|.lrc|.sbv|.vtt|.ttml"
    media_path: str = ""

    @property
    def media_extensions(self) -> set[str]:
        return {ext.strip().lower() for ext in self.media_type.split("|") if ext.strip()}

    @property
    def subtitle_extensions(self) -> list[str]:
        seen: set[str] = set()
        result: list[str] = []
        for ext in self.sub_type.split("|"):
            ext_clean = ext.strip()
            if ext_clean and ext_clean.lower() not in seen:
                seen.add(ext_clean.lower())
                result.append(ext_clean)
        return result


class EscapeConfig(BaseModel):
    literals: str = r"\()"
    folders: str = "failed,JAV_output"
    string: str = "1080p,720p,22-sht.me,-HD"


class EmbyConfig(BaseModel):
    emby_url: str = "http://localhost:8096"
    api_key: str = ""


class MarkConfig(BaseModel):
    poster_mark: bool = True
    thumb_mark: bool = True
    mark_size: int = Field(default=3, ge=1, le=5)
    mark_type: str = "SUB,LEAK,UNCENSORED"
    mark_pos: Literal["top_left", "top_right", "bottom_right", "bottom_left"] = "top_left"

    @property
    def enabled_marks(self) -> set[str]:
        return {m.strip().upper() for m in self.mark_type.split(",") if m.strip()}


class UncensoredConfig(BaseModel):
    uncensored_prefix: str = "S2M|BT|LAF|SMD"
    uncensored_poster: int = 0  # 0 = official small cover, 1 = crop thumb


class FileDownloadConfig(BaseModel):
    nfo: bool = True
    poster: bool = True
    fanart: bool = True
    thumb: bool = True


class ExtrafanartConfig(BaseModel):
    extrafanart_download: bool = False
    extrafanart_folder: str = "extrafanart"


def _as_bool(val: str | bool | int) -> bool:
    if isinstance(val, bool):
        return val
    return str(val).strip().lower() in {"1", "true", "yes", "on"}


def _as_float(val: str, default: float) -> float:
    try:
        return max(0.0, float(val))
    except (TypeError, ValueError):
        return default


class AppConfig(BaseModel):
    common: CommonConfig = Field(default_factory=CommonConfig)
    proxy: ProxyConfig = Field(default_factory=ProxyConfig)
    http: HttpBackendConfig = Field(default_factory=HttpBackendConfig)
    rate_limit: RateLimitConfig = Field(default_factory=RateLimitConfig)
    cookies: CookieConfig = Field(default_factory=CookieConfig)
    domains: DomainConfig = Field(default_factory=DomainConfig)
    name_rule: NameRuleConfig = Field(default_factory=NameRuleConfig)
    update_check: bool = False
    save_log: bool = True
    media: MediaConfig = Field(default_factory=MediaConfig)
    escape: EscapeConfig = Field(default_factory=EscapeConfig)
    debug_mode: bool = False
    emby: EmbyConfig = Field(default_factory=EmbyConfig)
    mark: MarkConfig = Field(default_factory=MarkConfig)
    uncensored: UncensoredConfig = Field(default_factory=UncensoredConfig)
    file_download: FileDownloadConfig = Field(default_factory=FileDownloadConfig)
    extrafanart: ExtrafanartConfig = Field(default_factory=ExtrafanartConfig)

    @classmethod
    def from_ini(cls, path: str | Path) -> AppConfig:
        p = Path(path)
        if not p.exists():
            return cls()
        cp = ConfigParser(interpolation=None)
        cp.read(p, encoding="utf-8")

        def get(sec: str, key: str, default: str = "") -> str:
            return cp.get(sec, key, fallback=default).strip()

        raw_proxy_type = get("proxy", "type", "no").lower()
        if raw_proxy_type not in {"no", "http", "socks5"}:
            raw_proxy_type = "no"

        raw_backend = get("http", "backend", "auto").lower()
        if raw_backend not in {"auto", "httpx", "curl_cffi"}:
            raw_backend = "auto"

        raw_mark_pos = get("mark", "mark_pos", "top_left")
        if raw_mark_pos not in {"top_left", "top_right", "bottom_right", "bottom_left"}:
            raw_mark_pos = "top_left"

        return cls(
            common=CommonConfig(
                main_mode=int(get("common", "main_mode", "1") or "1"),
                failed_output_folder=get("common", "failed_output_folder", "failed"),
                success_output_folder=get("common", "success_output_folder", "JAV_output"),
                failed_file_move=_as_bool(get("common", "failed_file_move", "1")),
                soft_link=_as_bool(get("common", "soft_link", "0")),
                show_poster=_as_bool(get("common", "show_poster", "1")),
                website=get("common", "website", "all") or "all",
            ),
            proxy=ProxyConfig(
                type=raw_proxy_type,  # type: ignore[arg-type]
                proxy=get("proxy", "proxy", ""),
                timeout=max(1, int(get("proxy", "timeout", "10") or "10")),
                retry=max(1, int(get("proxy", "retry", "3") or "3")),
            ),
            http=HttpBackendConfig(
                backend=raw_backend,  # type: ignore[arg-type]
                impersonate=get("http", "impersonate", "chrome124") or "chrome124",
            ),
            rate_limit=RateLimitConfig(
                default=_as_float(get("rate_limit", "default", "0.5"), 0.5),
                javdb=_as_float(get("rate_limit", "javdb", "3.0"), 3.0),
                javbus=_as_float(get("rate_limit", "javbus", "1.0"), 1.0),
                jav321=_as_float(get("rate_limit", "jav321", "0.5"), 0.5),
                dmm=_as_float(get("rate_limit", "dmm", "0.5"), 0.5),
                mgstage=_as_float(get("rate_limit", "mgstage", "0.5"), 0.5),
                avsox=_as_float(get("rate_limit", "avsox", "1.0"), 1.0),
                xcity=_as_float(get("rate_limit", "xcity", "0.5"), 0.5),
            ),
            cookies=CookieConfig(
                javbus=get("cookies", "javbus", ""),
                javdb=get("cookies", "javdb", ""),
                dmm=get("cookies", "dmm", "age_check_done=1"),
                mgstage=get("cookies", "mgstage", "adc=1"),
                jav321=get("cookies", "jav321", ""),
                avsox=get("cookies", "avsox", ""),
                xcity=get("cookies", "xcity", ""),
            ),
            domains=DomainConfig(
                javbus=get("domains", "javbus", "https://www.javbus.com"),
                javbus_us=get("domains", "javbus_us", "https://www.javbus.one"),
                javdb=get("domains", "javdb", "https://javdb.com"),
                jav321=get("domains", "jav321", "https://www.jav321.com"),
                avsox=get("domains", "avsox", "https://avsox.website"),
                mgstage=get("domains", "mgstage", "https://www.mgstage.com"),
                dmm=get("domains", "dmm", "https://www.dmm.co.jp"),
                xcity=get("domains", "xcity", "https://xcity.jp"),
            ),
            name_rule=NameRuleConfig(
                folder_name=get("Name_Rule", "folder_name", "actor/number-title-release"),
                naming_media=get("Name_Rule", "naming_media", "number-title"),
                naming_file=get("Name_Rule", "naming_file", "number"),
            ),
            update_check=_as_bool(get("update", "update_check", "0")),
            save_log=_as_bool(get("log", "save_log", "1")),
            media=MediaConfig(
                media_type=get("media", "media_type", ".mp4|.avi|.rmvb|.wmv|.mov|.mkv|.flv|.ts|.webm"),
                sub_type=get(
                    "media",
                    "sub_type",
                    ".smi|.srt|.idx|.sub|.sup|.psb|.ssa|.ass|.txt|.usf|.xss|.ssf|.rt|.lrc|.sbv|.vtt|.ttml",
                ),
                media_path=get("media", "media_path", "").replace("\\", "/"),
            ),
            escape=EscapeConfig(
                literals=get("escape", "literals", r"\()"),
                folders=get("escape", "folders", "failed,JAV_output"),
                string=get("escape", "string", "1080p,720p,22-sht.me,-HD"),
            ),
            debug_mode=_as_bool(get("debug_mode", "switch", "0")),
            emby=EmbyConfig(
                emby_url=get("emby", "emby_url", "http://localhost:8096"),
                api_key=get("emby", "api_key", ""),
            ),
            mark=MarkConfig(
                poster_mark=_as_bool(get("mark", "poster_mark", "1")),
                thumb_mark=_as_bool(get("mark", "thumb_mark", "1")),
                mark_size=min(5, max(1, int(get("mark", "mark_size", "3") or "3"))),
                mark_type=get("mark", "mark_type", "SUB,LEAK,UNCENSORED"),
                mark_pos=raw_mark_pos,  # type: ignore[arg-type]
            ),
            uncensored=UncensoredConfig(
                uncensored_prefix=get("uncensored", "uncensored_prefix", "S2M|BT|LAF|SMD"),
                uncensored_poster=int(get("uncensored", "uncensored_poster", "0") or "0"),
            ),
            file_download=FileDownloadConfig(
                nfo=_as_bool(get("file_download", "nfo", "1")),
                poster=_as_bool(get("file_download", "poster", "1")),
                fanart=_as_bool(get("file_download", "fanart", "1")),
                thumb=_as_bool(get("file_download", "thumb", "1")),
            ),
            extrafanart=ExtrafanartConfig(
                extrafanart_download=_as_bool(get("extrafanart", "extrafanart_download", "0")),
                extrafanart_folder=get("extrafanart", "extrafanart_folder", "extrafanart"),
            ),
        )

    def to_ini(self, path: str | Path) -> None:
        cp = ConfigParser(interpolation=None)
        cp["common"] = {
            "main_mode": str(self.common.main_mode),
            "failed_output_folder": self.common.failed_output_folder,
            "success_output_folder": self.common.success_output_folder,
            "failed_file_move": "1" if self.common.failed_file_move else "0",
            "soft_link": "1" if self.common.soft_link else "0",
            "show_poster": "1" if self.common.show_poster else "0",
            "website": self.common.website,
        }
        cp["proxy"] = {
            "type": self.proxy.type,
            "proxy": self.proxy.proxy,
            "timeout": str(self.proxy.timeout),
            "retry": str(self.proxy.retry),
        }
        cp["http"] = {
            "backend": self.http.backend,
            "impersonate": self.http.impersonate,
        }
        cp["rate_limit"] = {k: str(v) for k, v in self.rate_limit.model_dump().items()}
        cp["cookies"] = self.cookies.model_dump()
        cp["domains"] = self.domains.model_dump()
        cp["Name_Rule"] = self.name_rule.model_dump()
        cp["update"] = {"update_check": "1" if self.update_check else "0"}
        cp["log"] = {"save_log": "1" if self.save_log else "0"}
        cp["media"] = self.media.model_dump()
        cp["escape"] = self.escape.model_dump()
        cp["debug_mode"] = {"switch": "1" if self.debug_mode else "0"}
        cp["emby"] = self.emby.model_dump()
        cp["mark"] = {
            "poster_mark": "1" if self.mark.poster_mark else "0",
            "thumb_mark": "1" if self.mark.thumb_mark else "0",
            "mark_size": str(self.mark.mark_size),
            "mark_type": self.mark.mark_type,
            "mark_pos": self.mark.mark_pos,
        }
        cp["uncensored"] = {
            "uncensored_prefix": self.uncensored.uncensored_prefix,
            "uncensored_poster": str(self.uncensored.uncensored_poster),
        }
        cp["file_download"] = {
            "nfo": "1" if self.file_download.nfo else "0",
            "poster": "1" if self.file_download.poster else "0",
            "fanart": "1" if self.file_download.fanart else "0",
            "thumb": "1" if self.file_download.thumb else "0",
        }
        cp["extrafanart"] = {
            "extrafanart_download": "1" if self.extrafanart.extrafanart_download else "0",
            "extrafanart_folder": self.extrafanart.extrafanart_folder,
        }
        with open(path, "w", encoding="utf-8") as f:
            cp.write(f)


class MovieMetadata(BaseModel):
    """Normalized metadata returned by any site scraper."""

    number: str = ""
    title: str = ""
    studio: str = ""
    publisher: str = ""
    year: str = ""
    release: str = ""
    runtime: str = ""
    director: str = ""
    series: str = ""
    outline: str = ""
    score: str = ""
    actors: list[str] = Field(default_factory=list)
    actor_photo: dict[str, str] = Field(default_factory=dict)
    tags: list[str] = Field(default_factory=list)
    cover: str = ""
    cover_small: str = ""
    extrafanart: list[str] = Field(default_factory=list)
    imagecut: int = 1  # 0 = center crop, 1 = right-half DVD crop, 3 = uncensored small cover
    website: str = ""
    source: str = ""
    is_uncensored: bool = False

    @property
    def is_valid(self) -> bool:
        return bool(self.title and self.title.lower() not in {"none", "null"})

    @property
    def actor_display(self) -> str:
        if not self.actors:
            return "Unknown"
        if len(self.actors) >= 10:
            return ",".join(self.actors[:3]) + "等演员"
        return ",".join(self.actors)

    def render_template(self, template: str, max_length: int = 100) -> str:
        from avdc.number_parser import sanitize_filename

        safe_title = sanitize_filename(self.title).replace(" ", ".").replace("【", "").replace("】", "")
        replacements = {
            "title": safe_title or "unknown",
            "studio": sanitize_filename(self.studio) or "unknown",
            "publisher": sanitize_filename(self.publisher) or "unknown",
            "year": self.year or "unknown",
            "runtime": self.runtime or "unknown",
            "director": sanitize_filename(self.director) or "unknown",
            "actor": sanitize_filename(self.actor_display) or "Unknown",
            "release": self.release.replace("/", "-") or "unknown",
            "number": sanitize_filename(self.number) or "unknown",
            "series": sanitize_filename(self.series) or "unknown",
        }
        rendered = template
        for key, value in replacements.items():
            rendered = rendered.replace(key, value)
        rendered = rendered.replace("--", "-").strip("-")
        if len(rendered) > max_length and safe_title:
            rendered = rendered.replace(safe_title, safe_title[:70])
        return rendered


class MediaFileInfo(BaseModel):
    """Parsed metadata extracted from a local media file path."""

    filepath: Path
    number: str
    part: str = ""
    has_cn_sub: bool = False
    is_leak: bool = False
    is_uncensored: bool = False
