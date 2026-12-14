# PasteImg

A fast, lightweight, no-login image and album sharing web service packaged as a single Go binary with an embedded frontend, SQLite metadata store, and sharded local disk storage.

免登入快速圖片與相簿分享網站服務（Go 單一執行檔 + 嵌入式前端 + SQLite + 自動縮圖與過期清理）。

- **Source Code**: <https://github.com/timhuangt/pasteimg>
- **Supported Architectures**: `linux/amd64`, `linux/arm64`

## Features

- **Single Image Quick Share**: Upload via clipboard paste (`Ctrl+V` / `Cmd+V`), mobile/iPad "Paste from Clipboard" button, drag-and-drop, or file picker.
- **Album Mode (`/a/{id}`)**: Drag-and-drop or select multiple images (default up to 20 per album) with optional title, auto-generated lightweight thumbnails (`/thumb/{id}.jpg`), copy-all Markdown, and a fullscreen Lightbox supporting desktop keyboard arrows and mobile/iPad touch swipe.
- **Multi-Language & Theme**: Built-in **English**, **Traditional Chinese (`zh-Hant`)**, and **Japanese (`ja`)**, plus one-click **System / Light / Dark** theme switching.
- **Security & Privacy**:
  - Configurable max file size (default **10 MB**) and minimum dimensions (**10 × 10 px**)
  - Supports `PNG`, `JPEG`, `GIF`, and `WebP` only (blocks SVG to prevent XSS)
  - Decompression bomb protection (max **40 MP** pixels & multi-frame GIF guard)
  - Automatic EXIF/XMP metadata stripping while preserving JPEG orientation
  - Global storage quota (default **4096 MB**) and per-IP rate limiting
- **Auto-Expiration & Cleanup**: Default **7-day** retention (up to **30 days** max) with automatic background cleanup of expired images, thumbnails, and albums.
- **Anonymous Delete Token**: Uploaders can delete their own images or albums anytime using the token stored in their browser.

## Quick Start

### `docker run`

```bash
docker run -d \
  --name pasteimg \
  --restart unless-stopped \
  -p 8080:8080 \
  -e MAX_UPLOAD_MB=10 \
  -e MAX_STORAGE_MB=4096 \
  -e MAX_ALBUM_IMAGES=20 \
  -v pasteimg_data:/data \
  timhuang/pasteimg:latest
```

> Behind Cloudflare / Cloudflare Tunnel? Add `-e TRUST_PROXY=true -e TRUSTED_IP_HEADER=cf-connecting-ip -e BASE_URL=https://your-domain`. Behind Nginx / Caddy, set `TRUSTED_IP_HEADER=x-real-ip` or `x-forwarded-for`.

### `docker-compose.yml`

```yaml
services:
  pasteimg:
    image: timhuang/pasteimg:latest
    container_name: pasteimg
    ports:
      - "8080:8080"
    environment:
      ADDR: ":8080"
      DATA_DIR: "/data"
      # BASE_URL: "https://img.example.com"
      # TRUST_PROXY: "true"
      # TRUSTED_IP_HEADER: "cf-connecting-ip"  # Only applies when TRUST_PROXY=true
      MAX_UPLOAD_MB: "10"
      MAX_STORAGE_MB: "4096"
      MAX_ALBUM_IMAGES: "20"
      MAX_PIXELS: "40000000"
      DEFAULT_TTL: "168h"
      MAX_TTL: "720h"
      CLEANUP_INTERVAL: "10m"
      RATE_LIMIT_PER_MIN: "30"
      RATE_LIMIT_BURST: "20"
    volumes:
      - pasteimg_data:/data
    restart: unless-stopped

volumes:
  pasteimg_data:
```

Open `http://localhost:8080` after starting.

## Persistent Storage

All data is stored under `/data` inside the container:

- `/data/pasteimg.db` — SQLite metadata database (WAL mode)
- `/data/uploads/` — Sharded uploaded image files
- `/data/uploads/thumb/` — Auto-generated JPEG thumbnails

> If mounting a host directory (e.g. `-v ./data:/data`), the container runs as non-root UID `10001`. Either set `user: "${UID:-1000}:${GID:-1000}"` in Compose or run `chown -R 10001:10001 ./data`.

## Environment Variables

| Variable | Default | Description |
| :--- | :--- | :--- |
| `ADDR` | `:8080` | HTTP listen address |
| `DATA_DIR` | `/data` | Directory for SQLite DB and uploaded images |
| `BASE_URL` | *(auto)* | Public base URL prefix (e.g. `https://img.example.com`) |
| `TRUST_PROXY` | `false` | Master switch for reverse-proxy mode. When `false`, all proxy headers (including `TRUSTED_IP_HEADER`) are ignored. When `true`, trusts `X-Forwarded-Proto` and reads client IP from `TRUSTED_IP_HEADER` |
| `TRUSTED_IP_HEADER` | `x-forwarded-for` | **Only applies when `TRUST_PROXY=true`**. Single trusted client IP header: `cf-connecting-ip` (Cloudflare / Tunnel), `x-real-ip` (Nginx / Caddy), `x-forwarded-for` (rightmost IP), or `none` (`RemoteAddr`) |
| `MAX_UPLOAD_MB` | `10` | Max file size per upload in MB |
| `MAX_STORAGE_MB` | `4096` | Global active storage quota in MB (`0` = unlimited) |
| `MAX_ALBUM_IMAGES` | `20` | Max number of images per album |
| `MIN_DIMENSION` | `10` | Minimum image width and height in pixels |
| `MAX_PIXELS` | `40000000` | Maximum total pixels (`width × height`, default 40 MP) |
| `DEFAULT_TTL` | `168h` | Default retention period (7 days) |
| `MAX_TTL` | `720h` | Maximum allowed retention period (30 days) |
| `CLEANUP_INTERVAL` | `10m` | Background expired-image/album cleanup interval |
| `RATE_LIMIT_PER_MIN` | `30` | Per-IP upload limit per minute |
| `RATE_LIMIT_BURST` | `20` | Per-IP upload burst capacity |

## Healthcheck

Built-in `HEALTHCHECK` queries `GET /health` and returns JSON with service status and version:

```json
{"status":"ok","version":"0.8.2"}
```
