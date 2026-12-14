# PasteImg API Reference

PasteImg exposes a lightweight, zero-login HTTP/JSON API for uploading, viewing, organizing, and deleting images and albums.

## Table of Contents

- [Overview & Conventions](#overview--conventions)
- [Limits, TTL & Rate Limiting](#limits-ttl--rate-limiting)
- [Health Endpoint](#health-endpoint)
  - [`GET /health`](#get-health)
- [Image Endpoints](#image-endpoints)
  - [`POST /api/images`](#post-apiimages)
  - [`DELETE /api/images/{id}`](#delete-apiimagesid)
  - [`GET /raw/{id}.{ext}`](#get-rawidext)
  - [`GET /thumb/{id}.jpg`](#get-thumbidjpg)
  - [`GET /i/{id}`](#get-iid)
- [Album Endpoints](#album-endpoints)
  - [`POST /api/albums`](#post-apialbums)
  - [`PATCH /api/albums/{id}`](#patch-apialbumsid)
  - [`PATCH /api/albums/{id}/order`](#patch-apialbumsidorder)
  - [`DELETE /api/albums/{id}/images/{image_id}`](#delete-apialbumsidimagesimage_id)
  - [`DELETE /api/albums/{id}`](#delete-apialbumsid)
  - [`GET /a/{id}`](#get-aid)
- [End-to-End Examples](#end-to-end-examples)
- [ShareX Custom Uploader](#sharex-custom-uploader)

---

## Overview & Conventions

### Authentication & Ownership Tokens

PasteImg does not require user accounts or login:

- **Uploads & Album Creation** are open to anonymous clients (subject to IP rate limiting).
- **Per-Resource Tokens**:
  - Every uploaded image receives its own 256-bit random `delete_token`, returned once in the `201 Created` response.
  - Every created album receives its own 256-bit random `delete_token`, which authorizes all mutations on that album (adding photos, renaming, reordering, deleting individual photos, and deleting the album).
- Tokens are stored on the server only as SHA-256 hashes and verified in constant time. Pass tokens via request headers:
  - `X-Delete-Token`: required for `DELETE /api/images/{id}`, `DELETE /api/albums/{id}`, `DELETE /api/albums/{id}/images/{image_id}`, `PATCH /api/albums/{id}`, and `PATCH /api/albums/{id}/order`.
  - `X-Album-Token`: required when attaching an image to an album via `POST /api/images`.

### Localization

Error messages from `POST /api/images` and HTML pages support `zh-Hant`, `en`, and `ja`, resolved in the following order:

1. Query parameter `?lang=en|zh-Hant|ja`
2. Cookie `lang`
3. `Accept-Language` header (e.g. `Accept-Language: en-US,en;q=0.9`)

### Error Format

All API error responses return JSON:

```json
{
  "error": "file_too_large",
  "message": "Image exceeds the 10.00 MB size limit."
}
```

### HTTP Status Codes

| Status | Meaning |
| :--- | :--- |
| `200 OK` | Request succeeded with a response body |
| `201 Created` | Image or album successfully created |
| `204 No Content` | Mutation or deletion succeeded with an empty body |
| `304 Not Modified` | Resource matched client's `If-None-Match` ETag |
| `400 Bad Request` | Invalid parameters, unsupported format, dimensions too small, too many pixels, or album full |
| `401 Unauthorized` | Missing required `X-Delete-Token` or `X-Album-Token` header |
| `403 Forbidden` | Invalid token |
| `404 Not Found` | Resource does not exist, has expired, or was deleted |
| `413 Payload Too Large` | Uploaded image exceeds `MAX_UPLOAD_MB` |
| `429 Too Many Requests` | IP rate limit exceeded (check `Retry-After` header in seconds) |
| `507 Insufficient Storage` | Global active storage quota (`MAX_STORAGE_MB`) exceeded |

---

## Limits, TTL & Rate Limiting

Default limits (configurable via environment variables):

- **Allowed formats**: `PNG`, `JPEG`, `GIF`, `WebP` (SVG and non-image payloads are rejected)
- **Max file size**: `10 MB` (`MAX_UPLOAD_MB`)
- **Min dimensions**: `10 × 10 px` (`MIN_DIMENSION`)
- **Max total pixels**: `40,000,000` / 40 MP (`MAX_PIXELS`)
- **Animated GIF guard**: max `200` frames and `80,000,000` cumulative pixels
- **Metadata**: EXIF/XMP metadata is automatically stripped (JPEG orientation is normalized prior to stripping)
- **Retention (`expires_in`)**:
  - Default: `7d` (`DEFAULT_TTL`)
  - Maximum: `30d` (`MAX_TTL`)
  - Accepted formats: `<N>d` (e.g. `7d`, `30d`) or Go duration strings (e.g. `1h`, `24h`, `30m`)
- **Album capacity**: `20` images per album (`MAX_ALBUM_IMAGES`)
- **Global storage quota**: `4096 MB` (`MAX_STORAGE_MB`; `0` = unlimited)
- **Rate limiting**:
  - Uploads & album creation: `30/min`, burst `20` per IP (`RATE_LIMIT_PER_MIN`, `RATE_LIMIT_BURST`)
  - Mutations & deletions: `30/min`, burst `10` per IP
  - When throttled, responses return `429 Too Many Requests` with `Retry-After: <seconds>`.

---

## Health Endpoint

### `GET /health`

Checks HTTP server and SQLite database connectivity.

**Response `200 OK`**

```json
{
  "status": "ok",
  "version": "0.8.2"
}
```

**Response `503 Service Unavailable`**

```json
{
  "status": "unhealthy",
  "version": "0.8.2",
  "error": "database unavailable"
}
```

**Example**

```bash
curl -s http://localhost:8080/health
```

---

## Image Endpoints

### `POST /api/images`

Uploads a single image (standalone or attached to an existing album).

**Content-Type**: `multipart/form-data`

**Headers**

| Header | Required | Description |
| :--- | :--- | :--- |
| `X-Album-Token` | Conditional | Required when `album_id` is provided (must match the album's `delete_token`) |
| `Accept-Language` | Optional | Preferred language for validation error messages (`en`, `zh-Hant`, `ja`) |

**Form Fields**

| Field | Required | Description |
| :--- | :--- | :--- |
| `file` | Yes | Image binary (`PNG`, `JPEG`, `GIF`, or `WebP`) |
| `expires_in` | Optional | Retention duration (default `7d`, max `30d`). Ignored when `album_id` is set (inherits album expiry) |
| `album_id` | Optional | Attach this image to an existing active album |
| `sort_order` | Optional | Non-negative integer controlling display order within an album (default `0`) |

**Response `201 Created`**

```json
{
  "id": "aB3x9KpQ",
  "album_id": "mN7p2QrS",
  "url": "https://img.example.com/i/aB3x9KpQ",
  "raw_url": "https://img.example.com/raw/aB3x9KpQ.png",
  "thumb_url": "https://img.example.com/thumb/aB3x9KpQ.jpg",
  "width": 1280,
  "height": 720,
  "size_bytes": 184320,
  "mime_type": "image/png",
  "created_at": "2026-12-12T17:00:00Z",
  "expires_at": "2026-12-19T17:00:00Z",
  "delete_token": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
}
```

> `album_id` is omitted for standalone image uploads.

**Error Codes**

- `400`: `invalid_multipart`, `invalid_ttl`, `missing_file`, `invalid_image`, `album_full`
- `401`: `missing_album_token`
- `403`: `invalid_album_token`
- `404`: `album_not_found`
- `413`: `file_too_large`
- `429`: `rate_limited`
- `507`: `storage_quota_exceeded`

**Example**

```bash
curl -X POST http://localhost:8080/api/images \
  -H "Accept-Language: en" \
  -F "file=@./photo.png" \
  -F "expires_in=7d"
```

---

### `DELETE /api/images/{id}`

Permanently deletes a standalone image (file, thumbnail, and metadata record).

**Headers**

| Header | Required | Description |
| :--- | :--- | :--- |
| `X-Delete-Token` | Yes | The `delete_token` returned when the image was uploaded |

**Response**: `204 No Content`

**Error Codes**: `401` (`missing_token`), `403` (`invalid_token`), `404` (`not_found`), `429` (`rate_limited`)

**Example**

```bash
curl -X DELETE http://localhost:8080/api/images/aB3x9KpQ \
  -H "X-Delete-Token: <delete_token>"
```

---

### `GET /raw/{id}.{ext}`

Streams the original sanitized image binary.

- Supports conditional requests via `ETag` / `If-None-Match` (`304 Not Modified`).
- Returns `X-Content-Type-Options: nosniff`, `Content-Security-Policy: default-src 'none'; img-src 'self'; sandbox`, and `Cache-Control: public, max-age=<up_to_300>, must-revalidate`.
- Returns `404 Not Found` if missing, expired, deleted, or extension does not match.

---

### `GET /thumb/{id}.jpg`

Streams the auto-generated JPEG thumbnail (longest side ≤ `480px`). Falls back to the original image if no thumbnail exists. Supports `ETag` / `If-None-Match`.

---

### `GET /i/{id}`

Renders the HTML image share page (includes Open Graph `og:image` tags, dimensions, file size, expiry time, and copy helpers). Returns `404 Not Found` if missing or expired.

---

## Album Endpoints

### `POST /api/albums`

Creates a new empty album and returns its management token (`delete_token`).

**Content-Type**: `application/json` (or `application/x-www-form-urlencoded`)

**Request Body**

```json
{
  "title": "Trip Photos",
  "expires_in": "7d"
}
```

| Field | Required | Description |
| :--- | :--- | :--- |
| `title` | Optional | Album title (trimmed, truncated to 100 characters) |
| `expires_in` | Optional | Retention duration (default `7d`, max `30d`) |

**Response `201 Created`**

```json
{
  "id": "mN7p2QrS",
  "title": "Trip Photos",
  "url": "https://img.example.com/a/mN7p2QrS",
  "created_at": "2026-12-12T17:00:00Z",
  "expires_at": "2026-12-19T17:00:00Z",
  "delete_token": "3a7bd3e2360a3d29eea436fcfb7e44c735d117c42d1c1835420b6b9942dd4f1b",
  "max_images": 20
}
```

**Error Codes**: `400` (`invalid_json`, `invalid_ttl`), `429` (`rate_limited`)

**Example**

```bash
curl -X POST http://localhost:8080/api/albums \
  -H "Content-Type: application/json" \
  -d '{"title":"Trip Photos","expires_in":"7d"}'
```

---

### `PATCH /api/albums/{id}`

Updates the title of an existing active album.

**Headers**: `X-Delete-Token: <album_delete_token>` (required)

**Request Body**

```json
{
  "title": "Tokyo 2026"
}
```

**Response `200 OK`**

```json
{
  "id": "mN7p2QrS",
  "title": "Tokyo 2026"
}
```

**Error Codes**: `400` (`invalid_json`), `401` (`missing_token`), `403` (`invalid_token`), `404` (`not_found`), `429` (`rate_limited`)

**Example**

```bash
curl -X PATCH http://localhost:8080/api/albums/mN7p2QrS \
  -H "Content-Type: application/json" \
  -H "X-Delete-Token: <album_delete_token>" \
  -d '{"title":"Tokyo 2026"}'
```

---

### `PATCH /api/albums/{id}/order`

Reorders images inside an album atomically. The first image in `image_ids` becomes the album cover (`og:image`).

**Headers**: `X-Delete-Token: <album_delete_token>` (required)

**Request Body**

```json
{
  "image_ids": ["secondImg1", "firstImg01"]
}
```

**Response**: `204 No Content`

**Error Codes**: `400` (`invalid_json`, `invalid_order`), `401` (`missing_token`), `403` (`invalid_token`), `404` (`not_found`), `429` (`rate_limited`)

**Example**

```bash
curl -X PATCH http://localhost:8080/api/albums/mN7p2QrS/order \
  -H "Content-Type: application/json" \
  -H "X-Delete-Token: <album_delete_token>" \
  -d '{"image_ids":["secondImg1","firstImg01"]}'
```

---

### `DELETE /api/albums/{id}/images/{image_id}`

Deletes a single image belonging to the specified album (removes its original file, thumbnail, and database record). Images not belonging to album `{id}` return `404`.

**Headers**: `X-Delete-Token: <album_delete_token>` (required)

**Response**: `204 No Content`

**Error Codes**: `401` (`missing_token`), `403` (`invalid_token`), `404` (`not_found`), `429` (`rate_limited`)

**Example**

```bash
curl -X DELETE http://localhost:8080/api/albums/mN7p2QrS/images/aB3x9KpQ \
  -H "X-Delete-Token: <album_delete_token>"
```

---

### `DELETE /api/albums/{id}`

Permanently deletes an entire album along with all of its images and thumbnails.

**Headers**: `X-Delete-Token: <album_delete_token>` (required)

**Response**: `204 No Content`

**Error Codes**: `401` (`missing_token`), `403` (`invalid_token`), `404` (`not_found`), `429` (`rate_limited`)

**Example**

```bash
curl -X DELETE http://localhost:8080/api/albums/mN7p2QrS \
  -H "X-Delete-Token: <album_delete_token>"
```

---

### `GET /a/{id}`

Renders the HTML album share page (thumbnail grid, Lightbox preview, copy album URL & all-Markdown, and Open Graph cover preview). Returns `404 Not Found` if missing or expired.

---

## End-to-End Examples

### Create an Album, Upload Two Images, Reorder, and Delete

```bash
BASE="http://localhost:8080"

# 1. Create album
ALBUM_JSON=$(curl -sS -X POST "$BASE/api/albums" \
  -H "Content-Type: application/json" \
  -d '{"title":"Demo Album","expires_in":"7d"}')

ALBUM_ID=$(echo "$ALBUM_JSON" | jq -r '.id')
ALBUM_TOKEN=$(echo "$ALBUM_JSON" | jq -r '.delete_token')

# 2. Upload two images into the album
IMG1=$(curl -sS -X POST "$BASE/api/images" \
  -H "X-Album-Token: $ALBUM_TOKEN" \
  -F "file=@./img1.png" \
  -F "album_id=$ALBUM_ID" \
  -F "sort_order=0" | jq -r '.id')

IMG2=$(curl -sS -X POST "$BASE/api/images" \
  -H "X-Album-Token: $ALBUM_TOKEN" \
  -F "file=@./img2.jpg" \
  -F "album_id=$ALBUM_ID" \
  -F "sort_order=1" | jq -r '.id')

# 3. Swap image order (IMG2 becomes cover)
curl -sS -X PATCH "$BASE/api/albums/$ALBUM_ID/order" \
  -H "Content-Type: application/json" \
  -H "X-Delete-Token: $ALBUM_TOKEN" \
  -d "{\"image_ids\":[\"$IMG2\",\"$IMG1\"]}"

# 4. Share URL
echo "Album URL: $BASE/a/$ALBUM_ID"

# 5. Delete entire album when done
curl -sS -X DELETE "$BASE/api/albums/$ALBUM_ID" \
  -H "X-Delete-Token: $ALBUM_TOKEN"
```

---

## ShareX Custom Uploader

Save the following as `pasteimg.sxcu` and import it into ShareX (replace `https://img.example.com` with your server URL):

```json
{
  "Version": "15.0.0",
  "Name": "PasteImg",
  "DestinationType": "ImageUploader",
  "RequestMethod": "POST",
  "RequestURL": "https://img.example.com/api/images",
  "Body": "MultipartFormData",
  "Arguments": {
    "expires_in": "7d"
  },
  "FileFormName": "file",
  "URL": "{json:url}",
  "ThumbnailURL": "{json:thumb_url}"
}
```
