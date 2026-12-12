package i18n

import (
	"encoding/json"
	"html/template"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

const (
	LangZhHant = "zh-Hant"
	LangEn     = "en"
	LangJa     = "ja"

	CookieName = "lang"
)

// LocaleOption describes a selectable language in the UI.
type LocaleOption struct {
	Code  string
	Label string
}

// SupportedLocales lists available UI languages in display order.
var SupportedLocales = []LocaleOption{
	{Code: LangZhHant, Label: "繁體中文"},
	{Code: LangEn, Label: "English"},
	{Code: LangJa, Label: "日本語"},
}

// Normalize maps a raw language tag to a supported locale code.
// Returns ("", false) if unsupported.
func Normalize(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "_", "-")
	switch {
	case s == "zh-hant" || s == "zh-tw" || s == "zh-hk" || s == "zh-mo" || s == "zh" || strings.HasPrefix(s, "zh-"):
		return LangZhHant, true
	case s == "en" || strings.HasPrefix(s, "en-"):
		return LangEn, true
	case s == "ja" || strings.HasPrefix(s, "ja-"):
		return LangJa, true
	default:
		return "", false
	}
}

// Detect determines the preferred locale for an HTTP request.
// Priority: query ?lang= -> cookie "lang" -> Accept-Language header -> default (zh-Hant).
func Detect(r *http.Request) string {
	if r == nil {
		return LangZhHant
	}
	if q := r.URL.Query().Get("lang"); q != "" {
		if lang, ok := Normalize(q); ok {
			return lang
		}
	}
	if c, err := r.Cookie(CookieName); err == nil {
		if lang, ok := Normalize(c.Value); ok {
			return lang
		}
	}
	if accept := r.Header.Get("Accept-Language"); accept != "" {
		if lang, ok := parseAcceptLanguage(accept); ok {
			return lang
		}
	}
	return LangZhHant
}

type langWeight struct {
	tag string
	q   float64
	idx int
}

func parseAcceptLanguage(header string) (string, bool) {
	parts := strings.Split(header, ",")
	candidates := make([]langWeight, 0, len(parts))
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		seg := strings.Split(part, ";")
		tag := strings.TrimSpace(seg[0])
		q := 1.0
		for _, param := range seg[1:] {
			param = strings.TrimSpace(param)
			if strings.HasPrefix(strings.ToLower(param), "q=") {
				if parsed, err := strconv.ParseFloat(strings.TrimSpace(param[2:]), 64); err == nil {
					q = parsed
				}
			}
		}
		if q > 0 {
			candidates = append(candidates, langWeight{tag: tag, q: q, idx: i})
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].q != candidates[j].q {
			return candidates[i].q > candidates[j].q
		}
		return candidates[i].idx < candidates[j].idx
	})

	for _, c := range candidates {
		if lang, ok := Normalize(c.tag); ok {
			return lang, true
		}
	}
	return "", false
}

// Messages holds all localized strings for a single locale.
type Messages struct {
	LangCode string `json:"lang_code"`

	// Shared / Header
	SiteTitle      string `json:"site_title"`
	UploadNewBtn   string `json:"upload_new_btn"`
	LangAriaLabel  string `json:"lang_aria_label"`
	ThemeAriaLabel string `json:"theme_aria_label"`
	ThemeSystem     string `json:"theme_system"`
	ThemeLight      string `json:"theme_light"`
	ThemeDark       string `json:"theme_dark"`
	GitHubAriaLabel string `json:"github_aria_label"`

	// Index page
	BadgeFormat    string `json:"badge_format"`
	TTLLabel       string `json:"ttl_label"`
	TTL1h          string `json:"ttl_1h"`
	TTL24h         string `json:"ttl_24h"`
	TTL7d          string `json:"ttl_7d"`
	TTL30d         string `json:"ttl_30d"`
	DropAriaLabel  string `json:"drop_aria_label"`
	DropTitle      string `json:"drop_title"`
	DropSubPrefix  string `json:"drop_sub_prefix"`
	DropSubAction     string `json:"drop_sub_action"`
	DropSubSuffix     string `json:"drop_sub_suffix"`
	PasteClipboardBtn string `json:"paste_clipboard_btn"`
	DropHintFormat    string `json:"drop_hint_format"`
	UploadingText  string `json:"uploading_text"`

	// Result & Copy rows
	ResultHeading string `json:"result_heading"`
	OpenViewPage  string `json:"open_view_page"`
	ShareURLLabel string `json:"share_url_label"`
	RawURLLabel   string `json:"raw_url_label"`
	MarkdownLabel string `json:"markdown_label"`
	CopyBtn       string `json:"copy_btn"`
	CopyLinkBtn   string `json:"copy_link_btn"`

	// Recent uploads
	RecentHeading string `json:"recent_heading"`
	ClearRecent   string `json:"clear_recent"`
	DeleteBtn     string `json:"delete_btn"`

	// View page
	DimensionsLabel string `json:"dimensions_label"`
	SizeLabel       string `json:"size_label"`
	FormatLabel     string `json:"format_label"`
	ExpiresLabel    string `json:"expires_label"`
	OpenOriginalBtn string `json:"open_original_btn"`
	DeleteImageBtn  string `json:"delete_image_btn"`

	// 404 page
	NotFoundPageTitle string `json:"not_found_page_title"`
	NotFoundHeading   string `json:"not_found_heading"`
	NotFoundDesc      string `json:"not_found_desc"`
	BackHomeBtn       string `json:"back_home_btn"`

	// Frontend JS messages
	ToastCopied           string `json:"toast_copied"`
	ToastUploadSuccess    string `json:"toast_upload_success"`
	ToastDeleted          string `json:"toast_deleted"`
	ToastDeleteFailed     string `json:"toast_delete_failed"`
	ConfirmDeleteImage    string `json:"confirm_delete_image"`
	ConfirmDeleteShort    string `json:"confirm_delete_short"`
	ErrNoFileSelected     string `json:"err_no_file_selected"`
	ErrUnsupportedFormat  string `json:"err_unsupported_format"`
	ErrEmptyFile          string `json:"err_empty_file"`
	ErrFileTooLarge           string `json:"err_file_too_large"`
	ErrDimensionsTooSmall     string `json:"err_dimensions_too_small"`
	ErrTooManyPixels          string `json:"err_too_many_pixels"`
	ErrTooManyPixelsServer    string `json:"err_too_many_pixels_server"`
	ErrTooManyGIFFramesServer string `json:"err_too_many_gif_frames_server"`
	ErrStorageQuotaExceeded   string `json:"err_storage_quota_exceeded"`
	ErrImageUnreadable        string `json:"err_image_unreadable"`
	ErrUploadFailedHTTP     string `json:"err_upload_failed_http"`
	ErrNetwork              string `json:"err_network"`
	ErrClipboardUnsupported string `json:"err_clipboard_unsupported"`
	ErrClipboardDenied      string `json:"err_clipboard_denied"`
	ErrClipboardNoImage     string `json:"err_clipboard_no_image"`
	UploadingProgress       string `json:"uploading_progress"`
	ExpiresPrefix         string `json:"expires_prefix"`

	// Album & Lightbox
	ModeSingleBtn          string `json:"mode_single_btn"`
	ModeAlbumBtn           string `json:"mode_album_btn"`
	AlbumDropTitle         string `json:"album_drop_title"`
	AlbumDropSubPrefix     string `json:"album_drop_sub_prefix"`
	AlbumDropSubAction     string `json:"album_drop_sub_action"`
	AlbumTitlePlaceholder  string `json:"album_title_placeholder"`
	AlbumQueueHeading      string `json:"album_queue_heading"`
	AlbumUploadBtn         string `json:"album_upload_btn"`
	AlbumClearQueueBtn     string `json:"album_clear_queue_btn"`
	AlbumUntitledFormat    string `json:"album_untitled_format"`
	AlbumCountLabel        string `json:"album_count_label"`
	AlbumTotalSizeLabel    string `json:"album_total_size_label"`
	AlbumShareURLLabel     string `json:"album_share_url_label"`
	AlbumAllMarkdownLabel  string `json:"album_all_markdown_label"`
	AlbumDeleteBtn         string `json:"album_delete_btn"`
	AlbumOpenBtn           string `json:"album_open_btn"`
	AlbumEmptyHint         string `json:"album_empty_hint"`
	AlbumBadge             string `json:"album_badge"`
	ConfirmDeleteAlbum     string `json:"confirm_delete_album"`
	ErrAlbumFull           string `json:"err_album_full"`
	ErrAlbumFullServer     string `json:"err_album_full_server"`
	ToastAlbumUploaded     string `json:"toast_album_uploaded"`
	AlbumUploadingProgress string `json:"album_uploading_progress"`
	LightboxClose          string `json:"lightbox_close"`
	LightboxPrev           string `json:"lightbox_prev"`
	LightboxNext           string `json:"lightbox_next"`
	AlbumAddPhotosBtn      string `json:"album_add_photos_btn"`
	AlbumEditTitleBtn      string `json:"album_edit_title_btn"`
	AlbumSaveTitleBtn      string `json:"album_save_title_btn"`
	AlbumCancelBtn         string `json:"album_cancel_btn"`
	AlbumMoveLeftBtn       string `json:"album_move_left_btn"`
	AlbumMoveRightBtn      string `json:"album_move_right_btn"`
	AlbumReorderModeBtn    string `json:"album_reorder_mode_btn"`
	AlbumReorderDoneBtn    string `json:"album_reorder_done_btn"`
	AlbumReorderHint       string `json:"album_reorder_hint"`
	ToastTitleUpdated      string `json:"toast_title_updated"`
	ToastOrderSaved        string `json:"toast_order_saved"`
	ToastPhotoAdded        string `json:"toast_photo_added"`
	ToastUpdateFailed      string `json:"toast_update_failed"`
}

// JSON returns the messages serialized as safe inline JS JSON.
func (m Messages) JSON() template.JS {
	b, err := json.Marshal(m)
	if err != nil {
		return template.JS("{}")
	}
	return template.JS(b)
}

var catalogs = map[string]Messages{
	LangZhHant: {
		LangCode:       LangZhHant,
		SiteTitle:      "PasteImg — 快速圖片分享",
		UploadNewBtn:   "上傳新圖片",
		LangAriaLabel:  "切換語言",
		ThemeAriaLabel: "切換深淺色主題",
		ThemeSystem:     "系統",
		ThemeLight:      "淺色",
		ThemeDark:       "深色",
		GitHubAriaLabel: "在 GitHub 上檢視原始碼",

		BadgeFormat:    "免登入 · 限 %dMB · ≥ %d×%dpx",
		TTLLabel:       "圖片保存時間：",
		TTL1h:          "1 小時",
		TTL24h:         "24 小時",
		TTL7d:          "7 天（預設）",
		TTL30d:         "30 天（最長）",
		DropAriaLabel:  "上傳圖片區域",
		DropTitle:      "直接貼上圖片（Ctrl+V / Cmd+V）",
		DropSubPrefix:  "或將圖片拖曳到此處，或 ",
		DropSubAction:     "點擊選擇檔案",
		DropSubSuffix:     "",
		PasteClipboardBtn: "貼上剪貼簿圖片",
		DropHintFormat:    "支援 PNG、JPEG、GIF、WebP · 最大 %d MB · 最小 %d×%d px · 最高 %s MP（總像素） · 自動清除 EXIF",
		UploadingText:  "上傳中...",

		ResultHeading: "分享連結已產生",
		OpenViewPage:  "開啟檢視頁",
		ShareURLLabel: "分享頁連結",
		RawURLLabel:   "原圖直連 URL",
		MarkdownLabel: "Markdown",
		CopyBtn:       "複製",
		CopyLinkBtn:   "複製連結",

		RecentHeading: "本機近期上傳紀錄",
		ClearRecent:   "清除紀錄",
		DeleteBtn:     "刪除",

		DimensionsLabel: "尺寸：",
		SizeLabel:       "大小：",
		FormatLabel:     "格式：",
		ExpiresLabel:    "到期：",
		OpenOriginalBtn: "開啟原圖",
		DeleteImageBtn:  "刪除此圖片",

		NotFoundPageTitle: "找不到圖片 — PasteImg",
		NotFoundHeading:   "404 — 找不到此圖片",
		NotFoundDesc:      "圖片可能不存在、已被上傳者刪除，或已超過保存期限並自動清除。",
		BackHomeBtn:       "回到首頁上傳圖片",

		ToastCopied:           "已複製到剪貼簿",
		ToastUploadSuccess:    "圖片上傳成功！",
		ToastDeleted:          "圖片已刪除",
		ToastDeleteFailed:     "刪除失敗，請稍後再試",
		ConfirmDeleteImage:    "確定要永久刪除此圖片嗎？",
		ConfirmDeleteShort:    "確定要刪除此圖片？",
		ErrNoFileSelected:     "未選擇圖片檔案。",
		ErrUnsupportedFormat:  "不支援的圖片格式，僅支援 PNG、JPEG、GIF、WebP。",
		ErrEmptyFile:          "圖片檔案為空。",
		ErrFileTooLarge:           "圖片大小超過 {maxMB} MB 上限。",
		ErrDimensionsTooSmall:     "圖片尺寸過小（{w}×{h}），必須至少 {min}×{min} px。",
		ErrTooManyPixels:          "圖片總像素過高（{w}×{h}，約 {mp} MP），超過上限 {maxMP} MP，請縮小尺寸後再上傳。",
		ErrTooManyPixelsServer:    "圖片總像素（寬×高）超過上限 %s MP，請縮小尺寸後再上傳。",
		ErrTooManyGIFFramesServer: "動態 GIF 影格數或總像素超過系統上限，請縮減影格或尺寸後再上傳。",
		ErrStorageQuotaExceeded:   "伺服器儲存空間已達上限，請稍後再試。",
		ErrImageUnreadable:        "無法讀取圖片，請確認檔案未損毀。",
		ErrUploadFailedHTTP:     "上傳失敗（HTTP {status}）",
		ErrNetwork:              "網路錯誤，無法連線至伺服器。",
		ErrClipboardUnsupported: "此瀏覽器不支援按鈕讀取剪貼簿（需使用 HTTPS），請改用 Ctrl+V / Cmd+V 或選擇檔案。",
		ErrClipboardDenied:      "剪貼簿存取被拒絕，請允許權限後再試。",
		ErrClipboardNoImage:     "剪貼簿中沒有可上傳的圖片。",
		UploadingProgress:       "上傳中 {pct}%",
		ExpiresPrefix:         "到期：",

		ModeSingleBtn:          "單張快傳",
		ModeAlbumBtn:           "建立相簿",
		AlbumDropTitle:         "拖曳多張圖片到此處建立相簿",
		AlbumDropSubPrefix:     "或 ",
		AlbumDropSubAction:     "點擊選擇多張檔案",
		AlbumTitlePlaceholder:  "相簿標題（選填）",
		AlbumQueueHeading:      "待上傳相簿圖片",
		AlbumUploadBtn:         "建立並上傳相簿",
		AlbumClearQueueBtn:     "清空佇列",
		AlbumUntitledFormat:    "相簿 %s",
		AlbumCountLabel:        "圖片數：",
		AlbumTotalSizeLabel:    "總大小：",
		AlbumShareURLLabel:     "相簿分享連結",
		AlbumAllMarkdownLabel:  "全部圖片 Markdown",
		AlbumDeleteBtn:         "刪除整本相簿",
		AlbumOpenBtn:           "開啟相簿頁",
		AlbumEmptyHint:         "此相簿目前沒有圖片。",
		AlbumBadge:             "相簿",
		ConfirmDeleteAlbum:     "確定要永久刪除整本相簿與全部圖片嗎？",
		ErrAlbumFull:           "單本相簿最多只能包含 {max} 張圖片。",
		ErrAlbumFullServer:     "相簿已達最多 %d 張圖片上限。",
		ToastAlbumUploaded:     "相簿建立並上傳完成！",
		AlbumUploadingProgress: "正在上傳第 {cur}/{total} 張（{pct}%）",
		LightboxClose:          "關閉",
		LightboxPrev:           "上一張",
		LightboxNext:           "下一張",
		AlbumAddPhotosBtn:      "＋ 補傳圖片",
		AlbumEditTitleBtn:      "編輯標題",
		AlbumSaveTitleBtn:      "儲存",
		AlbumCancelBtn:         "取消",
		AlbumMoveLeftBtn:       "往前移",
		AlbumMoveRightBtn:      "往後移",
		AlbumReorderModeBtn:    "調整順序",
		AlbumReorderDoneBtn:    "完成排序",
		AlbumReorderHint:       "拖曳圖片或使用左右按鈕調整順序（第一張將作為封面）",
		ToastTitleUpdated:      "相簿標題已更新",
		ToastOrderSaved:        "圖片順序已儲存",
		ToastPhotoAdded:        "圖片已加入相簿",
		ToastUpdateFailed:      "更新失敗，請稍後再試",
	},
	LangEn: {
		LangCode:       LangEn,
		SiteTitle:      "PasteImg — Fast Image Sharing",
		UploadNewBtn:   "Upload New",
		LangAriaLabel:  "Select language",
		ThemeAriaLabel: "Select color theme",
		ThemeSystem:     "System",
		ThemeLight:      "Light",
		ThemeDark:       "Dark",
		GitHubAriaLabel: "View source on GitHub",

		BadgeFormat:    "No Login · Max %dMB · ≥ %d×%dpx",
		TTLLabel:       "Keep image for:",
		TTL1h:          "1 hour",
		TTL24h:         "24 hours",
		TTL7d:          "7 days (default)",
		TTL30d:         "30 days (max)",
		DropAriaLabel:  "Image upload area",
		DropTitle:      "Paste an image directly (Ctrl+V / Cmd+V)",
		DropSubPrefix:  "Or drag and drop here, or ",
		DropSubAction:     "click to choose a file",
		DropSubSuffix:     "",
		PasteClipboardBtn: "Paste from Clipboard",
		DropHintFormat:    "Supports PNG, JPEG, GIF, WebP · Max %d MB · Min %d×%d px · Max %s MP (total pixels) · EXIF stripped",
		UploadingText:  "Uploading...",

		ResultHeading: "Share Links Ready",
		OpenViewPage:  "Open View Page",
		ShareURLLabel: "Share Page URL",
		RawURLLabel:   "Direct Image URL",
		MarkdownLabel: "Markdown",
		CopyBtn:       "Copy",
		CopyLinkBtn:   "Copy Link",

		RecentHeading: "Recent Uploads (This Browser)",
		ClearRecent:   "Clear History",
		DeleteBtn:     "Delete",

		DimensionsLabel: "Dimensions: ",
		SizeLabel:       "Size: ",
		FormatLabel:     "Format: ",
		ExpiresLabel:    "Expires: ",
		OpenOriginalBtn: "Open Original",
		DeleteImageBtn:  "Delete Image",

		NotFoundPageTitle: "Image Not Found — PasteImg",
		NotFoundHeading:   "404 — Image Not Found",
		NotFoundDesc:      "This image does not exist, was deleted by its uploader, or has expired.",
		BackHomeBtn:       "Back to Home",

		ToastCopied:           "Copied to clipboard",
		ToastUploadSuccess:    "Image uploaded!",
		ToastDeleted:          "Image deleted",
		ToastDeleteFailed:     "Failed to delete image. Please try again.",
		ConfirmDeleteImage:    "Permanently delete this image?",
		ConfirmDeleteShort:    "Delete this image?",
		ErrNoFileSelected:     "No image file selected.",
		ErrUnsupportedFormat:  "Unsupported format. Only PNG, JPEG, GIF, and WebP are allowed.",
		ErrEmptyFile:          "The image file is empty.",
		ErrFileTooLarge:           "Image exceeds the {maxMB} MB size limit.",
		ErrDimensionsTooSmall:     "Image dimensions ({w}×{h}) are too small; minimum is {min}×{min} px.",
		ErrTooManyPixels:          "Image resolution is too high ({w}×{h}, ~{mp} MP), exceeding the {maxMP} MP limit. Please resize and try again.",
		ErrTooManyPixelsServer:    "Image total pixel count (width × height) exceeds the %s MP limit. Please resize and try again.",
		ErrTooManyGIFFramesServer: "Animated GIF exceeds the maximum allowed frame count or total pixels.",
		ErrStorageQuotaExceeded:   "Server storage quota exceeded. Please try again later.",
		ErrImageUnreadable:        "Unable to read image. Please check that the file is not corrupted.",
		ErrUploadFailedHTTP:     "Upload failed (HTTP {status})",
		ErrNetwork:              "Network error. Could not reach the server.",
		ErrClipboardUnsupported: "Clipboard button is not supported in this browser (requires HTTPS). Use Ctrl+V / Cmd+V or choose a file.",
		ErrClipboardDenied:      "Clipboard access was denied. Please allow permission and try again.",
		ErrClipboardNoImage:     "No image found in clipboard.",
		UploadingProgress:       "Uploading {pct}%",
		ExpiresPrefix:         "Expires: ",

		ModeSingleBtn:          "Single Image",
		ModeAlbumBtn:           "Create Album",
		AlbumDropTitle:         "Drag and drop multiple images to create an album",
		AlbumDropSubPrefix:     "Or ",
		AlbumDropSubAction:     "click to choose multiple files",
		AlbumTitlePlaceholder:  "Album title (optional)",
		AlbumQueueHeading:      "Album Upload Queue",
		AlbumUploadBtn:         "Create & Upload Album",
		AlbumClearQueueBtn:     "Clear Queue",
		AlbumUntitledFormat:    "Album %s",
		AlbumCountLabel:        "Images: ",
		AlbumTotalSizeLabel:    "Total size: ",
		AlbumShareURLLabel:     "Album Share URL",
		AlbumAllMarkdownLabel:  "All Images Markdown",
		AlbumDeleteBtn:         "Delete Album",
		AlbumOpenBtn:           "Open Album Page",
		AlbumEmptyHint:         "This album has no images.",
		AlbumBadge:             "Album",
		ConfirmDeleteAlbum:     "Permanently delete this entire album and all its images?",
		ErrAlbumFull:           "An album can contain at most {max} images.",
		ErrAlbumFullServer:     "Album has reached the maximum limit of %d images.",
		ToastAlbumUploaded:     "Album created and uploaded!",
		AlbumUploadingProgress: "Uploading {cur}/{total} ({pct}%)",
		LightboxClose:          "Close",
		LightboxPrev:           "Previous",
		LightboxNext:           "Next",
		AlbumAddPhotosBtn:      "+ Add Photos",
		AlbumEditTitleBtn:      "Edit Title",
		AlbumSaveTitleBtn:      "Save",
		AlbumCancelBtn:         "Cancel",
		AlbumMoveLeftBtn:       "Move Left",
		AlbumMoveRightBtn:      "Move Right",
		AlbumReorderModeBtn:    "Reorder",
		AlbumReorderDoneBtn:    "Done Reordering",
		AlbumReorderHint:       "Drag images or use arrows to reorder (first image becomes the cover)",
		ToastTitleUpdated:      "Album title updated",
		ToastOrderSaved:        "Image order saved",
		ToastPhotoAdded:        "Photos added to album",
		ToastUpdateFailed:      "Update failed. Please try again.",
	},
	LangJa: {
		LangCode:        LangJa,
		SiteTitle:       "PasteImg — かんたん画像共有",
		UploadNewBtn:    "アップロード",
		LangAriaLabel:  "言語を選択",
		ThemeAriaLabel: "カラーテーマを選択",
		ThemeSystem:     "システム",
		ThemeLight:      "ライト",
		ThemeDark:       "ダーク",
		GitHubAriaLabel: "GitHub でソースコードを見る",

		BadgeFormat:    "ログイン不要 · 最大 %dMB · %d×%dpx 以上",
		TTLLabel:       "画像の保存期間：",
		TTL1h:          "1 時間",
		TTL24h:         "24 時間",
		TTL7d:          "7 日間（デフォルト）",
		TTL30d:         "30 日間（最長）",
		DropAriaLabel:  "画像アップロードエリア",
		DropTitle:      "画像を直接貼り付け（Ctrl+V / Cmd+V）",
		DropSubPrefix:  "ここにドラッグ＆ドロップ、または ",
		DropSubAction:     "クリックしてファイルを選択",
		DropSubSuffix:     "",
		PasteClipboardBtn: "クリップボードから貼り付け",
		DropHintFormat:    "対応形式：PNG・JPEG・GIF・WebP · 最大 %d MB · 最小 %d×%d px · 最大 %s MP（総画素数） · EXIF 自動削除",
		UploadingText:  "アップロード中...",

		ResultHeading: "共有リンクを作成しました",
		OpenViewPage:  "共有ページを開く",
		ShareURLLabel: "共有ページ URL",
		RawURLLabel:   "画像直リンク URL",
		MarkdownLabel: "Markdown",
		CopyBtn:       "コピー",
		CopyLinkBtn:   "リンクをコピー",

		RecentHeading: "このブラウザの最近のアップロード",
		ClearRecent:   "履歴をクリア",
		DeleteBtn:     "削除",

		DimensionsLabel: "サイズ：",
		SizeLabel:       "容量：",
		FormatLabel:     "形式：",
		ExpiresLabel:    "有効期限：",
		OpenOriginalBtn: "元画像を開く",
		DeleteImageBtn:  "この画像を削除",

		NotFoundPageTitle: "画像が見つかりません — PasteImg",
		NotFoundHeading:   "404 — 画像が見つかりません",
		NotFoundDesc:      "この画像は存在しないか、投稿者により削除されたか、保存期限が切れています。",
		BackHomeBtn:       "トップページへ戻る",

		ToastCopied:           "クリップボードにコピーしました",
		ToastUploadSuccess:    "アップロードが完了しました！",
		ToastDeleted:          "画像を削除しました",
		ToastDeleteFailed:     "削除に失敗しました。もう一度お試しください。",
		ConfirmDeleteImage:    "この画像を完全に削除しますか？",
		ConfirmDeleteShort:    "この画像を削除しますか？",
		ErrNoFileSelected:     "画像ファイルが選択されていません。",
		ErrUnsupportedFormat:  "非対応の画像形式です。PNG・JPEG・GIF・WebP のみ対応しています。",
		ErrEmptyFile:          "画像ファイルが空です。",
		ErrFileTooLarge:           "画像サイズが上限の {maxMB} MB を超えています。",
		ErrDimensionsTooSmall:     "画像サイズが小さすぎます（{w}×{h}）。最小 {min}×{min} px 以上が必要です。",
		ErrTooManyPixels:          "画像の総画素数が上限を超えています（{w}×{h}、約 {mp} MP）。最大 {maxMP} MP 以下にリサイズして再試行してください。",
		ErrTooManyPixelsServer:    "画像の総画素数（幅×高さ）が上限の %s MP を超えています。リサイズしてから再試行してください。",
		ErrTooManyGIFFramesServer: "アニメーション GIF のフレーム数または総画素数が上限を超えています。",
		ErrStorageQuotaExceeded:   "サーバーの保存容量上限に達しました。しばらくしてから再試行してください。",
		ErrImageUnreadable:        "画像を読み込めませんでした。ファイルが破損していないか確認してください。",
		ErrUploadFailedHTTP:     "アップロードに失敗しました（HTTP {status}）",
		ErrNetwork:              "ネットワークエラーが発生しました。サーバーに接続できません。",
		ErrClipboardUnsupported: "このブラウザではボタンからのクリップボード読み取りに対応していません（HTTPS が必要です）。Ctrl+V / Cmd+V またはファイル選択をご利用ください。",
		ErrClipboardDenied:      "クリップボードへのアクセスが拒否されました。許可してからもう一度お試しください。",
		ErrClipboardNoImage:     "クリップボードに画像が見つかりませんでした。",
		UploadingProgress:       "アップロード中 {pct}%",
		ExpiresPrefix:         "有効期限：",

		ModeSingleBtn:          "単一画像",
		ModeAlbumBtn:           "アルバム作成",
		AlbumDropTitle:         "複数の画像をここにドラッグ＆ドロップしてアルバムを作成",
		AlbumDropSubPrefix:     "または ",
		AlbumDropSubAction:     "クリックして複数のファイルを選択",
		AlbumTitlePlaceholder:  "アルバムタイトル（任意）",
		AlbumQueueHeading:      "アップロード待ち画像",
		AlbumUploadBtn:         "アルバムを作成してアップロード",
		AlbumClearQueueBtn:     "クリア",
		AlbumUntitledFormat:    "アルバム %s",
		AlbumCountLabel:        "枚数：",
		AlbumTotalSizeLabel:    "合計容量：",
		AlbumShareURLLabel:     "アルバム共有 URL",
		AlbumAllMarkdownLabel:  "全画像 Markdown",
		AlbumDeleteBtn:         "アルバムを削除",
		AlbumOpenBtn:           "アルバムページを開く",
		AlbumEmptyHint:         "このアルバムには画像がありません。",
		AlbumBadge:             "アルバム",
		ConfirmDeleteAlbum:     "このアルバムとすべての画像を完全に削除しますか？",
		ErrAlbumFull:           "アルバムには最大 {max} 枚まで追加できます。",
		ErrAlbumFullServer:     "アルバムの最大枚数（%d 枚）に達しました。",
		ToastAlbumUploaded:     "アルバムを作成しました！",
		AlbumUploadingProgress: "{cur}/{total} 枚目をアップロード中（{pct}%）",
		LightboxClose:          "閉じる",
		LightboxPrev:           "前へ",
		LightboxNext:           "次へ",
		AlbumAddPhotosBtn:      "＋ 画像を追加",
		AlbumEditTitleBtn:      "タイトル編集",
		AlbumSaveTitleBtn:      "保存",
		AlbumCancelBtn:         "キャンセル",
		AlbumMoveLeftBtn:       "左へ移動",
		AlbumMoveRightBtn:      "右へ移動",
		AlbumReorderModeBtn:    "並び替え",
		AlbumReorderDoneBtn:    "並び替え完了",
		AlbumReorderHint:       "ドラッグまたは矢印ボタンで並び替え（1枚目が表紙になります）",
		ToastTitleUpdated:      "アルバムタイトルを更新しました",
		ToastOrderSaved:        "並び順を保存しました",
		ToastPhotoAdded:        "画像をアルバムに追加しました",
		ToastUpdateFailed:      "更新に失敗しました。もう一度お試しください。",
	},
}

// Get returns the Messages catalog for the given locale code (falling back to zh-Hant).
func Get(lang string) Messages {
	if m, ok := catalogs[lang]; ok {
		return m
	}
	return catalogs[LangZhHant]
}
