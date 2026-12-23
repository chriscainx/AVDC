#!/usr/bin/env python3
"""Double-click desktop launcher for AVDC v4.0 (WebUI + auto-open browser).

Designed for standalone PyInstaller executables: zero external Python or Qt required.
"""

from __future__ import annotations

import argparse
import socket
import sys
import threading
import time
import webbrowser
from pathlib import Path

from avdc import __version__
from avdc.models import AppConfig
from avdc.paths import resolve_config_path
from avdc.webui import create_web_server


def find_available_port(host: str = "127.0.0.1", preferred: int = 8080) -> int:
    """Return `preferred` if free on `host`, otherwise ask the OS for an ephemeral port."""
    if preferred > 0:
        with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
            try:
                s.bind((host, preferred))
                return preferred
            except OSError:
                pass
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind((host, 0))
        return int(s.getsockname()[1])


def ensure_config_exists(config_path: Path) -> Path:
    """Create a clean default config.ini on first launch if missing."""
    if not config_path.exists():
        config_path.parent.mkdir(parents=True, exist_ok=True)
        AppConfig().to_ini(config_path)
    return config_path


def build_launcher_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="AVDC",
        description=f"AVDC v{__version__} Standalone Desktop Launcher (WebUI)",
    )
    parser.add_argument("--version", action="version", version=f"AVDC {__version__}")
    parser.add_argument("--host", default="127.0.0.1", help="Bind host (default: 127.0.0.1)")
    parser.add_argument("--port", type=int, default=8080, help="Preferred port (default: 8080)")
    parser.add_argument("--config", default="", help="Optional path to config.ini")
    parser.add_argument("--no-browser", action="store_true", help="Start server without opening browser")
    return parser


def main(argv: list[str] | None = None) -> int:
    args = build_launcher_parser().parse_args(argv)
    cfg_path = ensure_config_exists(resolve_config_path(args.config or None))
    port = find_available_port(args.host, args.port)
    url = f"http://{args.host}:{port}"

    server = create_web_server(host=args.host, port=port, config_path=cfg_path)
    print(f"[*] AVDC v{__version__} running at {url}")
    print(f"[*] Config file: {cfg_path}")
    print("[*] Press Ctrl+C to stop.")

    if not args.no_browser:
        def _open_browser() -> None:
            time.sleep(0.5)
            webbrowser.open(url)

        threading.Thread(target=_open_browser, daemon=True).start()

    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("\n[*] AVDC stopped.")
    finally:
        server.server_close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
