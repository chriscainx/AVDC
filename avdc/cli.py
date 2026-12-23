"""Headless CLI & WebUI entrypoint for AVDC v4.0."""

from __future__ import annotations

import argparse
import sys
from pathlib import Path

from avdc import __version__
from avdc.emby import EmbyClient
from avdc.http_client import HttpClient
from avdc.image_ops import crop_poster_from_thumb, fix_poster_aspect
from avdc.models import AppConfig
from avdc.number_parser import discover_movies, parse_media_file
from avdc.pipeline import ScrapingPipeline
from avdc.webui import run_web_server


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="avdc",
        description=f"AVDC v{__version__} — Japanese movie metadata scraper & organizer (CLI / WebUI)",
    )
    parser.add_argument("--version", action="version", version=f"avdc {__version__}")
    parser.add_argument("-c", "--config", default="config.ini", help="Path to config.ini (default: config.ini)")

    sub = parser.add_subparsers(dest="command", required=True)

    # scrape
    p_scrape = sub.add_parser("scrape", help="Scrape metadata and organize a directory or single file")
    p_scrape.add_argument("--path", default="", help="Directory to scan (overrides media_path in config.ini)")
    p_scrape.add_argument("--file", default="", help="Single video file to scrape")
    p_scrape.add_argument("--site", default="", help="Force a specific site (javbus, javdb, dmm, mgstage, jav321, avsox, xcity)")
    p_scrape.add_argument("--number", default="", help="Override movie number (single-file mode)")
    p_scrape.add_argument("--url", default="", help="Override detail URL (single-file mode)")

    # parse (dry-run)
    p_parse = sub.add_parser("parse", help="Dry-run: list discovered videos and extracted numbers")
    p_parse.add_argument("path", help="Directory or single file to inspect")

    # crop (pure Pillow geometric crop, no cloud API)
    p_crop = sub.add_parser("crop", help="Crop a landscape thumb image into a 2:3 poster (local geometric crop)")
    p_crop.add_argument("thumb", help="Source thumb image path")
    p_crop.add_argument("poster", help="Output poster image path")
    p_crop.add_argument("--mode", type=int, choices=(0, 1), default=1, help="1=right-half DVD crop, 0=center 2:3 crop")

    # emby-sync
    p_emby = sub.add_parser("emby-sync", help="Upload matching local actor photos to Emby / Jellyfin")
    p_emby.add_argument("--actor-dir", default="Actor", help="Local directory containing actor photos")
    p_emby.add_argument("--dry-run", action="store_true", help="List matched actors without uploading")

    # web (modern zero-dependency WebUI)
    p_web = sub.add_parser("web", help="Launch the built-in browser WebUI dashboard")
    p_web.add_argument("--host", default="127.0.0.1", help="Bind host (default: 127.0.0.1; use 0.0.0.0 for NAS/LAN)")
    p_web.add_argument("--port", type=int, default=8080, help="Bind port (default: 8080)")

    return parser


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)

    if args.command == "web":
        return run_web_server(host=args.host, port=args.port, config_path=args.config)

    config = AppConfig.from_ini(args.config)

    if args.command == "parse":
        target = Path(args.path)
        files = [target] if target.is_file() else discover_movies(
            target, config.media.media_extensions, config.escape.folders
        )
        for f in files:
            info = parse_media_file(f, config)
            flags = []
            if info.part:
                flags.append(info.part)
            if info.has_cn_sub:
                flags.append("SUB")
            if info.is_leak:
                flags.append("LEAK")
            if info.is_uncensored:
                flags.append("UNCENSORED")
            flag_str = f" [{','.join(flags)}]" if flags else ""
            print(f"{info.number}\t{f.name}{flag_str}")
        return 0

    if args.command == "crop":
        out = crop_poster_from_thumb(args.thumb, args.poster, mode=args.mode)
        fix_poster_aspect(out)
        print(f"[+] Poster saved: {out}")
        return 0

    if args.command == "emby-sync":
        with HttpClient.from_config(config) as http:
            emby = EmbyClient(config.emby, http)
            matched = emby.sync_actor_folder(args.actor_dir, dry_run=args.dry_run)
            verb = "Would upload" if args.dry_run else "Uploaded"
            for name, pic in matched:
                print(f"[+] {verb}: {name} <- {pic.name}")
            print(f"[+] Total matched: {len(matched)}")
        return 0

    if args.command == "scrape":
        with ScrapingPipeline(
            config,
            on_log=print,
            on_progress=lambda cur, tot: print(f"[Progress] {cur}/{tot} ({int(cur * 100 / max(1, tot))}%)"),
        ) as pipeline:
            if args.file:
                res = pipeline.process_file(
                    args.file,
                    website=args.site or None,
                    appoint_number=args.number,
                    appoint_url=args.url,
                )
                return 0 if res.status == "success" else 1
            results = pipeline.process_directory(args.path or None, website=args.site or None)
            ok = sum(1 for r in results if r.status == "success")
            print(f"[+] Finished: {ok}/{len(results)} succeeded")
        return 0

    return 0


if __name__ == "__main__":
    sys.exit(main())
