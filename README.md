# PasteImg

[繁體中文](#繁體中文) | [English](#english) | [API Reference (EN)](./API.md)

---

## 繁體中文

免登入快速圖片分享網站服務（Go 單一執行檔 + 嵌入式前端 + SQLite + 本機分片儲存）。

### 功能特色

- **無需登入**：開啟首頁即可透過 `Ctrl+V` / `Cmd+V` 貼上、點擊「貼上剪貼簿圖片」按鈕（支援手機／iPad）、拖曳或選檔上傳。
- **多國語言與深淺色主題**：內建**繁體中文、英文、日文**三語系，以及**跟隨系統 / 淺色 / 深色**主題切換。
- **嚴格驗證與安全防護**：
  - 檔案大小上限預設 **10 MB**（前後端雙重把關，可透過 `MAX_UPLOAD_MB` 調整）
  - 圖片尺寸下限 **10 × 10 px**
  - 僅支援 `PNG`、`JPEG`、`GIF`、`WebP`（拒絕 SVG 等潛在 XSS 格式），內建多影格 GIF 與像素炸彈防護
  - 自動清除 EXIF/XMP 隱私資訊（含 JPEG 方向校正）
  - 內建全域儲存空間配額（預設 **4096 MB**）與 IP 上傳限流
- **自動過期與定期清理**：預設保存 **7 天**，最長 **30 天**，背景定期自動清理過期檔案與資料庫紀錄。
- **匿名刪除權杖**：上傳時核發 `delete_token` 並存於瀏覽器本機紀錄，讓上傳者可隨時主動刪除圖片。

### 快速啟動（使用 Docker Hub 映像檔）

Docker Hub：`timhuang/pasteimg`（支援 `linux/amd64`、`linux/arm64`）

#### 使用 `docker run`

```bash
docker run -d \
  --name pasteimg \
  --restart unless-stopped \
  -p 8080:8080 \
  -e MAX_UPLOAD_MB=10 \
  -e MAX_STORAGE_MB=4096 \
  -v pasteimg_data:/data \
  timhuang/pasteimg:latest
```

> 若前方有 Cloudflare（含 Cloudflare Tunnel），請加上 `-e TRUST_PROXY=true -e TRUSTED_IP_HEADER=cf-connecting-ip -e BASE_URL=https://你的網域`；若為 Nginx / Caddy 反向代理，請將 `TRUSTED_IP_HEADER` 設為 `x-real-ip` 或 `x-forwarded-for`。

#### 使用 `docker-compose.yml`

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
      # TRUSTED_IP_HEADER: "cf-connecting-ip"  # 僅在 TRUST_PROXY=true 時生效
      MAX_UPLOAD_MB: "10"
      MAX_STORAGE_MB: "4096"
      MAX_ALBUM_IMAGES: "20"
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

啟動與更新：

```bash
# 啟動
docker compose up -d

# 更新至最新版本
docker compose pull && docker compose up -d
```

啟動後瀏覽 <http://localhost:8080>。

### 從原始碼本機建置（Docker）

```bash
docker compose up --build -d
```

### API 文件

完整的 HTTP API 規格、`curl` 範例與 ShareX 整合設定請參考 [API.md](./API.md)（英文版）。

### 執行測試

使用本機 Go：

```bash
go test -race -v ./...
```

或使用 Docker：

```bash
docker run --rm -v "$PWD":/src -w /src golang:1.24-alpine sh -c "go test -v ./..."
```

### 環境變數設定

| 變數名稱 | 預設值 | 說明 |
| :--- | :--- | :--- |
| `ADDR` | `:8080` | 監聽位址 |
| `DATA_DIR` | `./data` | SQLite 資料庫與圖片儲存目錄 |
| `BASE_URL` | （自動推斷） | 對外公開網址前綴（例如 `https://img.example.com`） |
| `TRUST_PROXY` | `false` | 代理模式總開關。設為 `false` 時會**完全忽略所有代理標頭**（`TRUSTED_IP_HEADER` 不生效），只信任直接連線 `RemoteAddr`；設為 `true` 時才會信任 `X-Forwarded-Proto` 並依 `TRUSTED_IP_HEADER` 讀取客戶端 IP |
| `TRUSTED_IP_HEADER` | `x-forwarded-for` | **僅在 `TRUST_PROXY=true` 時生效**，指定唯一信任的客戶端 IP 標頭，防止跨代理偽造繞過限流：`cf-connecting-ip`（Cloudflare / Tunnel）、`x-real-ip`（Nginx / Caddy）、`x-forwarded-for`（取最右側 IP）、`none`（只信任 `X-Forwarded-Proto`，IP 仍看 `RemoteAddr`） |
| `MAX_UPLOAD_MB` | `10` | 單檔大小上限（MB，預設 10MB） |
| `MAX_STORAGE_MB` | `4096` | 全域總儲存空間配額（MB，預設 4GB；設為 `0` 不限） |
| `MAX_ALBUM_IMAGES` | `20` | 單本相簿最多圖片張數 |
| `MIN_DIMENSION` | `10` | 最小寬高像素 |
| `MAX_PIXELS` | `40000000` | 單張圖片最大總像素（`寬×高`，預設 40 MP） |
| `DEFAULT_TTL` | `168h` | 預設過期時間（7 天） |
| `MAX_TTL` | `720h` | 最長過期時間（30 天） |
| `CLEANUP_INTERVAL` | `10m` | 過期清理排程間隔 |
| `RATE_LIMIT_PER_MIN` | `30` | 單一 IP 每分鐘上傳次數限制 |
| `RATE_LIMIT_BURST` | `20` | 單一 IP 突發上傳次數上限 |

---

## English

A fast, no-login image sharing web service built as a single Go binary with an embedded frontend, SQLite metadata store, and sharded local disk storage.

### Features

- **No Login Required**: Upload images instantly via clipboard paste (`Ctrl+V` / `Cmd+V`), the dedicated "Paste from Clipboard" button (mobile & iPad friendly), drag-and-drop, or file picker.
- **Multi-Language & Theme Support**: Built-in **Traditional Chinese (`zh-Hant`), English (`en`), and Japanese (`ja`)**, plus **System / Light / Dark** theme switching.
- **Strict Validation & Security**:
  - Configurable max file size, defaulting to **10 MB** (validated on both client and server; adjustable via `MAX_UPLOAD_MB`)
  - Minimum dimensions of **10 × 10 px**
  - Supports `PNG`, `JPEG`, `GIF`, and `WebP` only (rejects SVG to prevent XSS) with multi-frame GIF and pixel decompression bomb protection
  - Automatically strips EXIF/XMP metadata (preserving proper JPEG orientation)
  - Global active storage quota (default **4096 MB**) and per-IP rate limiting
- **Expiration & Scheduled Cleanup**: Keeps images for **7 days** by default (up to **30 days** max), with a built-in background worker that periodically purges expired files and database records.
- **Anonymous Delete Token**: Returns a per-image `delete_token` stored in the uploader's browser history so anonymous users can delete their own uploads at any time.

### Quick Start (Docker Hub)

Docker Hub image: `timhuang/pasteimg` (supports `linux/amd64` and `linux/arm64`)

#### Using `docker run`

```bash
docker run -d \
  --name pasteimg \
  --restart unless-stopped \
  -p 8080:8080 \
  -e MAX_UPLOAD_MB=10 \
  -e MAX_STORAGE_MB=4096 \
  -v pasteimg_data:/data \
  timhuang/pasteimg:latest
```

> When running behind Cloudflare / Cloudflare Tunnel, add `-e TRUST_PROXY=true -e TRUSTED_IP_HEADER=cf-connecting-ip -e BASE_URL=https://your-domain`. Behind Nginx / Caddy, set `TRUSTED_IP_HEADER=x-real-ip` or `x-forwarded-for`.

#### Using `docker-compose.yml`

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
      # TRUSTED_IP_HEADER: "cf-connecting-ip"  # 僅在 TRUST_PROXY=true 時生效
      MAX_UPLOAD_MB: "10"
      MAX_STORAGE_MB: "4096"
      MAX_ALBUM_IMAGES: "20"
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

Start and update:

```bash
# Start
docker compose up -d

# Pull and update to latest version
docker compose pull && docker compose up -d
```

Open <http://localhost:8080> in your browser.

### Build Locally from Source (Docker)

```bash
docker compose up --build -d
```

### API Documentation

See [API.md](./API.md) for the complete HTTP API specification, `curl` workflows, and ShareX uploader configuration.

### Running Tests

With local Go:

```bash
go test -race -v ./...
```

Or with Docker:

```bash
docker run --rm -v "$PWD":/src -w /src golang:1.24-alpine sh -c "go test -v ./..."
```

### Environment Variables

| Variable | Default | Description |
| :--- | :--- | :--- |
| `ADDR` | `:8080` | HTTP listen address |
| `DATA_DIR` | `./data` | Directory for the SQLite database and uploaded images |
| `BASE_URL` | (auto-detected) | Public base URL prefix (e.g. `https://img.example.com`) |
| `TRUST_PROXY` | `false` | Master switch for proxy mode. When `false`, **all proxy headers are ignored** (`TRUSTED_IP_HEADER` has no effect) and `RemoteAddr` is used. When `true`, trusts `X-Forwarded-Proto` and extracts client IP from `TRUSTED_IP_HEADER` |
| `TRUSTED_IP_HEADER` | `x-forwarded-for` | **Only takes effect when `TRUST_PROXY=true`**. Selects the single trusted client IP header to prevent spoofing: `cf-connecting-ip` (Cloudflare / Tunnel), `x-real-ip` (Nginx / Caddy), `x-forwarded-for` (rightmost entry), or `none` (keep `RemoteAddr`) |
| `MAX_UPLOAD_MB` | `10` | Maximum upload file size in MB (default: 10 MB) |
| `MAX_STORAGE_MB` | `4096` | Global active storage quota in MB (default: 4 GB; `0` = unlimited) |
| `MAX_ALBUM_IMAGES` | `20` | Maximum number of images per album |
| `MIN_DIMENSION` | `10` | Minimum image width and height in pixels |
| `MAX_PIXELS` | `40000000` | Maximum total pixel count (`width × height`, default: 40 MP) |
| `DEFAULT_TTL` | `168h` | Default image retention period (7 days) |
| `MAX_TTL` | `720h` | Maximum allowed retention period (30 days) |
| `CLEANUP_INTERVAL` | `10m` | Interval for the background expiration cleanup worker |
| `RATE_LIMIT_PER_MIN` | `30` | Per-IP upload rate limit per minute |
| `RATE_LIMIT_BURST` | `20` | Per-IP upload burst capacity |
