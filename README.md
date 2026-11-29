# PasteImg

[繁體中文](#繁體中文) | [English](#english)

---

## 繁體中文

免登入快速圖片分享網站服務（Go 單一執行檔 + 嵌入式前端 + SQLite + 本機分片儲存）。

### 功能特色

- **無需登入**：開啟首頁即可透過 `Ctrl+V` / `Cmd+V` 貼上、拖曳或點擊選檔上傳。
- **多國語言介面**：內建**繁體中文、英文、日文**三語系，支援依瀏覽器語系自動偵測與頁面手動切換。
- **嚴格驗證**：
  - 檔案大小上限預設 **10 MB**（前後端雙重把關，可透過 `MAX_UPLOAD_MB` 或 `MAX_UPLOAD_BYTES` 調整）
  - 圖片尺寸下限 **10 × 10 px**
  - 僅支援 `PNG`、`JPEG`、`GIF`、`WebP`（拒絕 SVG 等潛在 XSS 格式），內建圖片炸彈防護
  - 自動清除 EXIF 隱私資訊（含 JPEG 方向校正）
- **自動過期與定期清理**：預設保存 **7 天**，最長 **30 天**，背景定期自動清理過期檔案與資料庫紀錄。
- **匿名刪除權杖**：上傳時核發 `delete_token` 並存於瀏覽器本機紀錄，讓上傳者可隨時主動刪除圖片。

### 快速啟動（Docker）

```bash
docker compose up --build -d
```

啟動後瀏覽 <http://localhost:8080>。

### 執行測試

使用本機 Go：

```bash
go test -race -v ./...
```

或使用 Docker：

```bash
docker run --rm -v "$PWD":/src -w /src golang:1.22-alpine sh -c "go mod tidy && go test -v ./..."
```

### 環境變數設定

| 變數名稱 | 預設值 | 說明 |
| :--- | :--- | :--- |
| `ADDR` | `:8080` | 監聽位址 |
| `DATA_DIR` | `./data` | SQLite 資料庫與圖片儲存目錄 |
| `BASE_URL` | （自動推斷） | 對外公開網址前綴（例如 `https://img.example.com`） |
| `TRUST_PROXY` | `false` | 是否信任 `X-Forwarded-For` / `X-Real-IP` / `X-Forwarded-Proto` |
| `MAX_UPLOAD_MB` | `10` | 單檔大小上限（MB，預設 10MB） |
| `MAX_UPLOAD_BYTES` | `10485760` | 單檔大小上限（bytes，若同時設定優先於 `MAX_UPLOAD_MB`） |
| `MAX_STORAGE_MB` | `4096` | 全域總儲存空間配額（MB，預設 4GB；設為 `0` 不限） |
| `MAX_STORAGE_BYTES` | `4294967296` | 全域總儲存空間配額（bytes，優先於 `MAX_STORAGE_MB`） |
| `MIN_DIMENSION` | `10` | 最小寬高像素 |
| `DEFAULT_TTL` | `168h` | 預設過期時間（7 天） |
| `MAX_TTL` | `720h` | 最長過期時間（30 天） |
| `CLEANUP_INTERVAL` | `10m` | 過期清理排程間隔 |
| `RATE_LIMIT_PER_MIN` | `10` | 單一 IP 每分鐘上傳次數限制 |
| `RATE_LIMIT_BURST` | `5` | 單一 IP 突發上傳次數上限 |

---

## English

A fast, no-login image sharing web service built as a single Go binary with an embedded frontend, SQLite metadata store, and sharded local disk storage.

### Features

- **No Login Required**: Upload images instantly via clipboard paste (`Ctrl+V` / `Cmd+V`), drag-and-drop, or file picker.
- **Multi-Language UI**: Built-in support for **Traditional Chinese (`zh-Hant`), English (`en`), and Japanese (`ja`)**, with automatic browser language detection and manual switching.
- **Strict Validation & Privacy**:
  - Configurable max file size, defaulting to **10 MB** (validated on both client and server; adjustable via `MAX_UPLOAD_MB` or `MAX_UPLOAD_BYTES`)
  - Minimum dimensions of **10 × 10 px**
  - Supports `PNG`, `JPEG`, `GIF`, and `WebP` only (rejects SVG to prevent XSS) with decompression bomb protection
  - Automatically strips EXIF/XMP metadata (preserving proper JPEG orientation)
- **Expiration & Scheduled Cleanup**: Keeps images for **7 days** by default (up to **30 days** max), with a built-in background worker that periodically purges expired files and database records.
- **Anonymous Delete Token**: Returns a per-image `delete_token` stored in the uploader's browser history so anonymous users can delete their own uploads at any time.

### Quick Start (Docker)

```bash
docker compose up --build -d
```

Open <http://localhost:8080> in your browser.

### Running Tests

With local Go:

```bash
go test -race -v ./...
```

Or with Docker:

```bash
docker run --rm -v "$PWD":/src -w /src golang:1.22-alpine sh -c "go mod tidy && go test -v ./..."
```

### Environment Variables

| Variable | Default | Description |
| :--- | :--- | :--- |
| `ADDR` | `:8080` | HTTP listen address |
| `DATA_DIR` | `./data` | Directory for the SQLite database and uploaded images |
| `BASE_URL` | (auto-detected) | Public base URL prefix (e.g. `https://img.example.com`) |
| `TRUST_PROXY` | `false` | Trust `X-Forwarded-For` / `X-Real-IP` / `X-Forwarded-Proto` headers |
| `MAX_UPLOAD_MB` | `10` | Maximum upload file size in MB (default: 10 MB) |
| `MAX_UPLOAD_BYTES` | `10485760` | Maximum upload file size in bytes (takes precedence over `MAX_UPLOAD_MB`) |
| `MAX_STORAGE_MB` | `4096` | Global active storage quota in MB (default: 4 GB; `0` = unlimited) |
| `MAX_STORAGE_BYTES` | `4294967296` | Global active storage quota in bytes (takes precedence over `MAX_STORAGE_MB`) |
| `MIN_DIMENSION` | `10` | Minimum image width and height in pixels |
| `DEFAULT_TTL` | `168h` | Default image retention period (7 days) |
| `MAX_TTL` | `720h` | Maximum allowed retention period (30 days) |
| `CLEANUP_INTERVAL` | `10m` | Interval for the background expiration cleanup worker |
| `RATE_LIMIT_PER_MIN` | `10` | Per-IP upload rate limit per minute |
| `RATE_LIMIT_BURST` | `5` | Per-IP upload burst capacity |
