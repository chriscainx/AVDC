# AVDC v5.0 (Go Standalone Edition)

Modernized, pure-Go rewrite of [moyy996/AVDC](https://github.com/moyy996/AVDC) — single static executable (~8.6 MB), zero Python/runtime dependencies, embedded dark WebUI, all 7 site scrapers, per-site cookies & rate limiting, XML-safe NFO generation, pure-Go poster cropping & embedded watermark badges (all Baidu AI / cloud face-recognition code removed).

## Highlights

- **Single Static Binary (`CGO_ENABLED=0`)**: No Python, no DLLs, no installer. Double-click `AVDC.exe` to start the embedded dark WebUI and open your browser automatically.
- **7 Built-in Scrapers + Smart Router**: JavBus (censored/uncensored/Western), JavDB, Jav321, DMM/FANZA, MGStage, AVSOX, XCity.
- **Resilient HTTP Layer**: HTTP/HTTPS/SOCKS5 proxy, retry with backoff, per-site `DomainRateLimiter`, and per-site `[cookies]` injection via `config.ini`.
- **Pure-Go Media Pipeline**: Geometric 2:3 poster cropping (right-half or centered), blurred-background aspect-ratio padding, embedded `SUB`/`LEAK`/`UNCENSORED` PNG watermarks, XML-safe Kodi/Emby/Jellyfin `.nfo` generation, and Emby/Jellyfin actor portrait sync.

## Quick Start

### Standalone Binary (from GitHub Releases)
1. Download `AVDC-windows-x64.zip` (or `AVDC-linux-x64.tar.gz`) from **Releases**.
2. Extract and double-click `AVDC.exe` — your browser opens the WebUI automatically.

### CLI Usage
```bash
# Start WebUI (default when run with no arguments)
./avdc web --host 127.0.0.1 --port 8080

# Batch scrape and organize a directory
./avdc run --path /path/to/videos --site all

# Preview parsed movie numbers without scraping
./avdc parse /path/to/videos

# Query a single number and print JSON metadata
./avdc scrape --site javbus SSIS-001

# Sync local actor portraits to Emby/Jellyfin (add --apply to upload)
./avdc emby-sync --dir Actor
```

## Build from Source

Requires Go 1.22+:
```bash
go test -v ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o AVDC.exe ./cmd/avdc
```
