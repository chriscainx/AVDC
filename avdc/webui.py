"""Zero-dependency local WebUI server backed by Python's stdlib ThreadingHTTPServer."""

from __future__ import annotations

import json
import threading
from http import HTTPStatus
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from typing import Any

from avdc import __version__
from avdc.emby import EmbyClient
from avdc.http_client import HttpClient
from avdc.models import AppConfig
from avdc.paths import resolve_asset_path
from avdc.number_parser import discover_movies, parse_media_file
from avdc.pipeline import ProcessResult, ScrapingPipeline

_INDEX_HTML = resolve_asset_path("avdc", "web_assets", "index.html")


class WebUIState:
    """Thread-safe shared state for background scraping jobs."""

    def __init__(self, config_path: str | Path = "config.ini") -> None:
        self.config_path = Path(config_path)
        self.lock = threading.Lock()
        self.running = False
        self.progress = 0
        self.total = 0
        self.logs: list[str] = []
        self.items: list[dict[str, Any]] = []

    def load_config(self) -> AppConfig:
        return AppConfig.from_ini(self.config_path)

    def save_config(self, payload: dict[str, Any]) -> AppConfig:
        cfg = AppConfig.model_validate(payload)
        cfg.to_ini(self.config_path)
        return cfg

    def append_log(self, msg: str) -> None:
        with self.lock:
            self.logs.append(msg)
            if len(self.logs) > 500:
                self.logs = self.logs[-500:]

    def set_progress(self, cur: int, tot: int) -> None:
        with self.lock:
            self.progress = cur
            self.total = tot

    def record_item(self, res: ProcessResult) -> None:
        with self.lock:
            self.items.append(
                {
                    "number": res.number,
                    "filename": res.filepath.name,
                    "status": res.status,
                    "source": res.metadata.source if res.metadata else "",
                    "message": res.message,
                }
            )

    def snapshot(self) -> dict[str, Any]:
        with self.lock:
            return {
                "version": __version__,
                "running": self.running,
                "progress": self.progress,
                "total": self.total,
                "logs": list(self.logs),
                "items": list(self.items),
            }

    def start_scrape(self, *, path: str = "", site: str = "") -> bool:
        with self.lock:
            if self.running:
                return False
            self.running = True
            self.progress = 0
            self.total = 0
            self.logs = []
            self.items = []

        def _worker() -> None:
            try:
                cfg = self.load_config()
                with ScrapingPipeline(
                    cfg,
                    on_log=self.append_log,
                    on_progress=self.set_progress,
                    on_item_done=self.record_item,
                ) as pipeline:
                    pipeline.process_directory(path or None, website=site or None)
            except Exception as exc:
                self.append_log(f"[-] Error: {exc}")
            finally:
                with self.lock:
                    self.running = False

        t = threading.Thread(target=_worker, daemon=True)
        t.start()
        return True


def create_web_server(
    host: str = "127.0.0.1",
    port: int = 8080,
    config_path: str | Path = "config.ini",
) -> ThreadingHTTPServer:
    """Create a configured ThreadingHTTPServer serving the AVDC WebUI and REST API."""
    state = WebUIState(config_path=config_path)
    html_bytes = _INDEX_HTML.read_bytes()

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, format: str, *args: object) -> None:
            # Keep stdout clean during CLI/test execution
            pass

        def _send_json(self, status: int, payload: Any) -> None:
            body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json; charset=utf-8")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def _read_json(self) -> dict[str, Any]:
            length = int(self.headers.get("Content-Length", "0") or "0")
            if length <= 0:
                return {}
            raw = self.rfile.read(length)
            return dict(json.loads(raw.decode("utf-8")))

        def do_GET(self) -> None:
            if self.path in ("/", "/index.html"):
                self.send_response(HTTPStatus.OK)
                self.send_header("Content-Type", "text/html; charset=utf-8")
                self.send_header("Content-Length", str(len(html_bytes)))
                self.end_headers()
                self.wfile.write(html_bytes)
                return
            if self.path == "/api/config":
                self._send_json(HTTPStatus.OK, state.load_config().model_dump())
                return
            if self.path == "/api/status":
                self._send_json(HTTPStatus.OK, state.snapshot())
                return
            self._send_json(HTTPStatus.NOT_FOUND, {"error": "not found"})

        def do_POST(self) -> None:
            try:
                body = self._read_json()
            except Exception as exc:
                self._send_json(HTTPStatus.BAD_REQUEST, {"error": str(exc)})
                return

            if self.path == "/api/config":
                try:
                    saved = state.save_config(body)
                    self._send_json(HTTPStatus.OK, saved.model_dump())
                except Exception as exc:
                    self._send_json(HTTPStatus.BAD_REQUEST, {"error": str(exc)})
                return

            if self.path == "/api/parse":
                cfg = state.load_config()
                target = Path(str(body.get("path", "")).strip() or cfg.media.media_path)
                files = (
                    [target]
                    if target.is_file()
                    else discover_movies(target, cfg.media.media_extensions, cfg.escape.folders)
                )
                items = []
                for f in files:
                    info = parse_media_file(f, cfg)
                    items.append(
                        {
                            "filename": f.name,
                            "number": info.number,
                            "part": info.part,
                            "has_cn_sub": info.has_cn_sub,
                            "is_leak": info.is_leak,
                            "is_uncensored": info.is_uncensored,
                        }
                    )
                self._send_json(HTTPStatus.OK, {"items": items})
                return

            if self.path == "/api/scrape/start":
                started = state.start_scrape(
                    path=str(body.get("path", "")).strip(),
                    site=str(body.get("site", "")).strip(),
                )
                if not started:
                    self._send_json(HTTPStatus.CONFLICT, {"error": "scrape already running"})
                    return
                self._send_json(HTTPStatus.ACCEPTED, {"started": True})
                return

            if self.path == "/api/emby/sync":
                cfg = state.load_config()
                actor_dir = str(body.get("actor_dir", "Actor")).strip() or "Actor"
                dry_run = bool(body.get("dry_run", True))
                with HttpClient.from_config(cfg) as http:
                    emby = EmbyClient(cfg.emby, http)
                    matched = emby.sync_actor_folder(actor_dir, dry_run=dry_run)
                self._send_json(
                    HTTPStatus.OK,
                    {"items": [{"actor": name, "file": p.name} for name, p in matched]},
                )
                return

            self._send_json(HTTPStatus.NOT_FOUND, {"error": "not found"})

    return ThreadingHTTPServer((host, port), Handler)


def run_web_server(host: str = "127.0.0.1", port: int = 8080, config_path: str = "config.ini") -> int:
    server = create_web_server(host=host, port=port, config_path=config_path)
    print(f"[*] AVDC v{__version__} WebUI listening on http://{host}:{port}")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("\n[*] WebUI stopped.")
    finally:
        server.server_close()
    return 0
