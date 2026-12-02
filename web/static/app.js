(function () {
  const STORAGE_KEY = "pasteimg_recent_uploads_v1";
  const ALLOWED_TYPES = new Set([
    "image/png",
    "image/jpeg",
    "image/gif",
    "image/webp",
  ]);

  function readJSONScript(id) {
    const el = document.getElementById(id);
    if (!el || !el.textContent) return null;
    try {
      return JSON.parse(el.textContent);
    } catch {
      return null;
    }
  }

  const cfg = readJSONScript("pasteimg-config") || {
    maxBytes: 10 * 1024 * 1024,
    maxMB: 10,
    minDimension: 10,
    maxPixels: 40000000,
    maxMP: "40",
  };

  const t = readJSONScript("pasteimg-i18n") || {
    lang_code: "zh-Hant",
    uploading_text: "上傳中...",
    copy_link_btn: "複製連結",
    delete_btn: "刪除",
    toast_copied: "已複製到剪貼簿",
    toast_upload_success: "圖片上傳成功！",
    toast_deleted: "圖片已刪除",
    toast_delete_failed: "刪除失敗，請稍後再試",
    confirm_delete_image: "確定要永久刪除此圖片嗎？",
    confirm_delete_short: "確定要刪除此圖片？",
    err_no_file_selected: "未選擇圖片檔案。",
    err_unsupported_format: "不支援的圖片格式，僅支援 PNG、JPEG、GIF、WebP。",
    err_empty_file: "圖片檔案為空。",
    err_file_too_large: "圖片大小超過 {maxMB} MB 上限。",
    err_dimensions_too_small: "圖片尺寸過小（{w}×{h}），必須至少 {min}×{min} px。",
    err_too_many_pixels: "圖片總像素過高（{w}×{h}，約 {mp} MP），超過上限 {maxMP} MP，請縮小尺寸後再上傳。",
    err_image_unreadable: "無法讀取圖片，請確認檔案未損毀。",
    err_upload_failed_http: "上傳失敗（HTTP {status}）",
    err_network: "網路錯誤，無法連線至伺服器。",
    err_clipboard_unsupported: "此瀏覽器不支援按鈕讀取剪貼簿（需使用 HTTPS），請改用 Ctrl+V / Cmd+V 或選擇檔案。",
    err_clipboard_denied: "剪貼簿存取被拒絕，請允許權限後再試。",
    err_clipboard_no_image: "剪貼簿中沒有可上傳的圖片。",
    uploading_progress: "上傳中 {pct}%",
    expires_prefix: "到期：",
  };

  function fmt(templateStr, vars) {
    return String(templateStr).replace(/\{(\w+)\}/g, (_, k) =>
      vars[k] !== undefined ? String(vars[k]) : ""
    );
  }

  // Theme switcher (system / light / dark) persisted in localStorage.
  const THEME_KEY = "pasteimg_theme_v1";
  const themeSelect = document.getElementById("themeSelect");
  function applyTheme(mode) {
    if (mode === "light" || mode === "dark") {
      document.documentElement.dataset.theme = mode;
    } else {
      delete document.documentElement.dataset.theme;
    }
  }
  if (themeSelect) {
    let savedTheme = "system";
    try {
      const v = localStorage.getItem(THEME_KEY);
      if (v === "light" || v === "dark" || v === "system") savedTheme = v;
    } catch {
      // Ignore storage errors.
    }
    themeSelect.value = savedTheme;
    applyTheme(savedTheme);

    themeSelect.addEventListener("change", () => {
      const mode = themeSelect.value;
      applyTheme(mode);
      try {
        localStorage.setItem(THEME_KEY, mode);
      } catch {
        // Ignore storage errors.
      }
    });
  }

  // Language switcher (persists via cookie and reloads without stale ?lang= param).
  const langSelect = document.getElementById("langSelect");
  if (langSelect) {
    langSelect.addEventListener("change", () => {
      const nextLang = langSelect.value;
      document.cookie =
        "lang=" +
        encodeURIComponent(nextLang) +
        "; path=/; max-age=31536000; SameSite=Lax";
      const url = new URL(window.location.href);
      url.searchParams.delete("lang");
      window.location.href = url.toString();
    });
  }

  let toastTimer = null;

  function showToast(msg) {
    const toast = document.getElementById("toast");
    if (!toast) return;
    toast.textContent = msg;
    toast.classList.remove("hidden");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => toast.classList.add("hidden"), 2400);
  }

  async function copyText(text) {
    try {
      await navigator.clipboard.writeText(text);
      showToast(t.toast_copied);
    } catch {
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.style.position = "fixed";
      ta.style.opacity = "0";
      document.body.appendChild(ta);
      ta.select();
      document.execCommand("copy");
      document.body.removeChild(ta);
      showToast(t.toast_copied);
    }
  }

  function loadRecent() {
    try {
      const raw = localStorage.getItem(STORAGE_KEY);
      const list = raw ? JSON.parse(raw) : [];
      const now = Date.now();
      return list.filter(
        (item) => !item.expires_at || Date.parse(item.expires_at) > now
      );
    } catch {
      return [];
    }
  }

  function saveRecent(list) {
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(list.slice(0, 20)));
    } catch {
      // Ignore storage quota errors.
    }
  }

  function addRecent(item) {
    const list = loadRecent().filter((x) => x.id !== item.id);
    list.unshift(item);
    saveRecent(list);
  }

  function removeRecent(id) {
    const list = loadRecent().filter((x) => x.id !== id);
    saveRecent(list);
  }

  function formatDateLocal(iso) {
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    try {
      return d.toLocaleString(t.lang_code || undefined);
    } catch {
      return d.toLocaleString();
    }
  }

  function formatBytes(b) {
    if (b >= 1024 * 1024) return (b / (1024 * 1024)).toFixed(2) + " MB";
    if (b >= 1024) return (b / 1024).toFixed(1) + " KB";
    return b + " B";
  }

  // Bind all copy buttons on both index and view pages.
  document.addEventListener("click", (e) => {
    const btn = e.target.closest(".copy-btn");
    if (!btn) return;
    const targetId = btn.getAttribute("data-target");
    const input = document.getElementById(targetId);
    if (input) {
      copyText(input.value);
    }
  });

  // View page initialization.
  const viewCard = document.querySelector(".view-card");
  if (viewCard) {
    const expiresEl = document.getElementById("expiresDisplay");
    if (expiresEl && expiresEl.dataset.iso) {
      expiresEl.textContent = formatDateLocal(expiresEl.dataset.iso);
    }

    const imageId = viewCard.dataset.imageId;
    const rec = loadRecent().find((x) => x.id === imageId);
    const delBtn = document.getElementById("deleteImageBtn");
    if (rec && rec.delete_token && delBtn) {
      delBtn.classList.remove("hidden");
      delBtn.addEventListener("click", async () => {
        if (!confirm(t.confirm_delete_image)) return;
        const res = await fetch("/api/images/" + encodeURIComponent(imageId), {
          method: "DELETE",
          headers: { "X-Delete-Token": rec.delete_token },
        });
        if (res.ok || res.status === 404) {
          removeRecent(imageId);
          window.location.href = "/";
        } else {
          showToast(t.toast_delete_failed);
        }
      });
    }
    return;
  }

  // Index page initialization.
  const dropZone = document.getElementById("dropZone");
  const fileInput = document.getElementById("fileInput");
  const ttlSelect = document.getElementById("ttlSelect");
  const progressWrap = document.getElementById("progressWrap");
  const progressBar = document.getElementById("progressBar");
  const progressText = document.getElementById("progressText");
  const errorBox = document.getElementById("errorBox");
  const resultCard = document.getElementById("resultCard");
  const recentSection = document.getElementById("recentSection");
  const recentList = document.getElementById("recentList");
  const clearRecentBtn = document.getElementById("clearRecentBtn");

  if (!dropZone || !fileInput) return;

  function showError(msg) {
    errorBox.textContent = msg;
    errorBox.classList.remove("hidden");
  }

  function clearError() {
    errorBox.textContent = "";
    errorBox.classList.add("hidden");
  }

  function readImageDimensions(file) {
    return new Promise((resolve, reject) => {
      const url = URL.createObjectURL(file);
      const img = new Image();
      img.onload = () => {
        const dims = { width: img.naturalWidth, height: img.naturalHeight };
        URL.revokeObjectURL(url);
        resolve(dims);
      };
      img.onerror = () => {
        URL.revokeObjectURL(url);
        reject(new Error(t.err_image_unreadable));
      };
      img.src = url;
    });
  }

  async function validateFile(file) {
    if (!file) return t.err_no_file_selected;
    if (file.type && !ALLOWED_TYPES.has(file.type)) {
      return t.err_unsupported_format;
    }
    if (file.size === 0) {
      return t.err_empty_file;
    }
    if (file.size > cfg.maxBytes) {
      return fmt(t.err_file_too_large, { maxMB: cfg.maxMB || 5 });
    }
    try {
      const dims = await readImageDimensions(file);
      if (dims.width < cfg.minDimension || dims.height < cfg.minDimension) {
        return fmt(t.err_dimensions_too_small, {
          w: dims.width,
          h: dims.height,
          min: cfg.minDimension,
        });
      }
      const totalPixels = dims.width * dims.height;
      if (cfg.maxPixels > 0 && totalPixels > cfg.maxPixels) {
        return fmt(t.err_too_many_pixels, {
          w: dims.width,
          h: dims.height,
          mp: (totalPixels / 1000000).toFixed(1),
          maxMP: cfg.maxMP || Math.round(cfg.maxPixels / 1000000),
        });
      }
    } catch (err) {
      return err.message;
    }
    return null;
  }

  function uploadFile(file) {
    clearError();
    const formData = new FormData();
    formData.append("file", file);
    if (ttlSelect) {
      formData.append("expires_in", ttlSelect.value);
    }

    progressWrap.classList.remove("hidden");
    progressBar.style.width = "0%";
    progressText.textContent = t.uploading_text;

    const xhr = new XMLHttpRequest();
    xhr.open("POST", "/api/images");

    xhr.upload.addEventListener("progress", (e) => {
      if (e.lengthComputable) {
        const pct = Math.round((e.loaded / e.total) * 100);
        progressBar.style.width = pct + "%";
        progressText.textContent = fmt(t.uploading_progress, { pct });
      }
    });

    xhr.onload = () => {
      progressWrap.classList.add("hidden");
      let payload = null;
      try {
        payload = JSON.parse(xhr.responseText);
      } catch {
        // Non-JSON response
      }

      if (xhr.status >= 200 && xhr.status < 300 && payload) {
        renderResult(payload);
        addRecent(payload);
        renderRecent();
        showToast(t.toast_upload_success);
      } else {
        const msg =
          (payload && payload.message) ||
          fmt(t.err_upload_failed_http, { status: xhr.status });
        showError(msg);
      }
    };

    xhr.onerror = () => {
      progressWrap.classList.add("hidden");
      showError(t.err_network);
    };

    xhr.send(formData);
  }

  async function handleFile(file) {
    clearError();
    const errMsg = await validateFile(file);
    if (errMsg) {
      showError(errMsg);
      return;
    }
    uploadFile(file);
  }

  function renderResult(data) {
    document.getElementById("resultPreview").src = data.raw_url;
    document.getElementById("openViewLink").href = data.url;
    document.getElementById("shareUrlInput").value = data.url;
    document.getElementById("rawUrlInput").value = data.raw_url;
    document.getElementById("mdInput").value = `![${data.id}](${data.raw_url})`;
    document.getElementById("resultMeta").textContent =
      `${data.width}×${data.height} · ${formatBytes(data.size_bytes)} · ${t.expires_prefix}${formatDateLocal(data.expires_at)}`;
    resultCard.classList.remove("hidden");
  }

  function renderRecent() {
    const items = loadRecent();
    if (items.length === 0) {
      recentSection.classList.add("hidden");
      return;
    }
    recentSection.classList.remove("hidden");
    recentList.innerHTML = "";

    items.forEach((item) => {
      const li = document.createElement("li");
      li.className = "recent-item";

      const left = document.createElement("div");
      left.className = "recent-left";

      const thumb = document.createElement("img");
      thumb.className = "recent-thumb";
      thumb.src = item.raw_url;
      thumb.alt = item.id;

      const info = document.createElement("div");
      info.className = "recent-info";

      const link = document.createElement("a");
      link.className = "recent-link";
      link.href = item.url;
      link.target = "_blank";
      link.rel = "noopener";
      link.textContent = item.url;

      const sub = document.createElement("div");
      sub.className = "recent-sub";
      sub.textContent = `${item.width}×${item.height} · ${t.expires_prefix}${formatDateLocal(item.expires_at)}`;

      info.appendChild(link);
      info.appendChild(sub);
      left.appendChild(thumb);
      left.appendChild(info);

      const actions = document.createElement("div");
      actions.className = "recent-actions";

      const copyBtn = document.createElement("button");
      copyBtn.type = "button";
      copyBtn.className = "btn btn-secondary";
      copyBtn.textContent = t.copy_link_btn;
      copyBtn.addEventListener("click", () => copyText(item.url));
      actions.appendChild(copyBtn);

      if (item.delete_token) {
        const delBtn = document.createElement("button");
        delBtn.type = "button";
        delBtn.className = "btn btn-danger";
        delBtn.textContent = t.delete_btn;
        delBtn.addEventListener("click", async () => {
          if (!confirm(t.confirm_delete_short)) return;
          const res = await fetch("/api/images/" + encodeURIComponent(item.id), {
            method: "DELETE",
            headers: { "X-Delete-Token": item.delete_token },
          });
          if (res.ok || res.status === 404) {
            removeRecent(item.id);
            renderRecent();
            showToast(t.toast_deleted);
          } else {
            showToast(t.toast_delete_failed);
          }
        });
        actions.appendChild(delBtn);
      }

      li.appendChild(left);
      li.appendChild(actions);
      recentList.appendChild(li);
    });
  }

  // Click / keyboard open picker.
  const pasteClipboardBtn = document.getElementById("pasteClipboardBtn");
  if (pasteClipboardBtn) {
    pasteClipboardBtn.addEventListener("click", async (e) => {
      e.stopPropagation();
      clearError();
      if (!navigator.clipboard || typeof navigator.clipboard.read !== "function") {
        showError(t.err_clipboard_unsupported);
        return;
      }
      try {
        const items = await navigator.clipboard.read();
        for (let i = 0; i < items.length; i++) {
          const item = items[i];
          const imageType =
            item.types.find((type) => ALLOWED_TYPES.has(type)) ||
            item.types.find((type) => type.startsWith("image/"));
          if (imageType) {
            const blob = await item.getType(imageType);
            const ext = imageType.split("/")[1] || "png";
            const file = new File([blob], "clipboard." + ext, { type: imageType });
            handleFile(file);
            return;
          }
        }
        showError(t.err_clipboard_no_image);
      } catch (err) {
        if (err && (err.name === "NotAllowedError" || err.name === "SecurityError")) {
          showError(t.err_clipboard_denied);
        } else {
          showError(t.err_clipboard_no_image);
        }
      }
    });
  }

  dropZone.addEventListener("click", (e) => {
    if (e.target.closest("#pasteClipboardBtn")) return;
    fileInput.click();
  });
  dropZone.addEventListener("keydown", (e) => {
    if (e.target.closest("#pasteClipboardBtn")) return;
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      fileInput.click();
    }
  });

  fileInput.addEventListener("change", () => {
    if (fileInput.files && fileInput.files[0]) {
      handleFile(fileInput.files[0]);
      fileInput.value = "";
    }
  });

  // Drag & drop support.
  ["dragenter", "dragover"].forEach((ev) => {
    dropZone.addEventListener(ev, (e) => {
      e.preventDefault();
      dropZone.classList.add("drag-over");
    });
  });

  ["dragleave", "drop"].forEach((ev) => {
    dropZone.addEventListener(ev, (e) => {
      e.preventDefault();
      dropZone.classList.remove("drag-over");
    });
  });

  dropZone.addEventListener("drop", (e) => {
    const file = e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files[0];
    if (file) handleFile(file);
  });

  // Global clipboard paste support (Ctrl+V / Cmd+V).
  document.addEventListener("paste", (e) => {
    const items = e.clipboardData && e.clipboardData.items;
    if (!items) return;
    for (let i = 0; i < items.length; i++) {
      if (items[i].type && items[i].type.startsWith("image/")) {
        const file = items[i].getAsFile();
        if (file) {
          e.preventDefault();
          handleFile(file);
          return;
        }
      }
    }
  });

  if (clearRecentBtn) {
    clearRecentBtn.addEventListener("click", () => {
      saveRecent([]);
      renderRecent();
    });
  }

  renderRecent();
})();
