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
    maxAlbumImages: 20,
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
    toast_title_updated: "相簿標題已更新",
    toast_order_saved: "圖片順序已儲存",
    toast_photo_added: "圖片已加入相簿",
    toast_update_failed: "更新失敗，請稍後再試",
    confirm_delete_image: "確定要永久刪除此圖片嗎？",
    confirm_delete_short: "確定要刪除此圖片？",
    confirm_delete_album: "確定要永久刪除整本相簿與全部圖片嗎？",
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
    err_album_full: "單本相簿最多只能包含 {max} 張圖片。",
    uploading_progress: "上傳中 {pct}%",
    album_uploading_progress: "正在上傳第 {cur}/{total} 張（{pct}%）",
    toast_album_uploaded: "相簿建立並上傳完成！",
    album_badge: "相簿",
    album_reorder_mode_btn: "調整順序",
    album_reorder_done_btn: "完成排序",
    album_move_left_btn: "往前移",
    album_move_right_btn: "往後移",
    expires_prefix: "到期：",
  };

  function fmt(templateStr, vars) {
    return String(templateStr).replace(/\{(\w+)\}/g, (_, k) =>
      vars[k] !== undefined ? String(vars[k]) : ""
    );
  }

  // Theme switcher (system -> light -> dark cycle button) persisted in localStorage.
  const THEME_KEY = "pasteimg_theme_v1";
  const THEME_CYCLE = ["system", "light", "dark"];
  const THEME_ICONS = { system: "💻", light: "☀️", dark: "🌙" };
  const themeToggleBtn = document.getElementById("themeToggleBtn");

  function applyTheme(mode) {
    if (mode === "light" || mode === "dark") {
      document.documentElement.dataset.theme = mode;
    } else {
      delete document.documentElement.dataset.theme;
    }
    if (themeToggleBtn) {
      const labels = {
        system: t.theme_system || "System",
        light: t.theme_light || "Light",
        dark: t.theme_dark || "Dark",
      };
      themeToggleBtn.textContent = THEME_ICONS[mode] || THEME_ICONS.system;
      const tip = `${t.theme_aria_label || "Theme"}: ${labels[mode] || labels.system}`;
      themeToggleBtn.title = tip;
      themeToggleBtn.setAttribute("aria-label", tip);
    }
  }

  let currentTheme = "system";
  try {
    const v = localStorage.getItem(THEME_KEY);
    if (v === "light" || v === "dark" || v === "system") currentTheme = v;
  } catch {
    // Ignore storage errors.
  }
  applyTheme(currentTheme);

  if (themeToggleBtn) {
    themeToggleBtn.addEventListener("click", () => {
      const nextIdx = (THEME_CYCLE.indexOf(currentTheme) + 1) % THEME_CYCLE.length;
      currentTheme = THEME_CYCLE[nextIdx];
      applyTheme(currentTheme);
      try {
        localStorage.setItem(THEME_KEY, currentTheme);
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
    const list = loadRecent().filter(
      (x) => !(x.id === item.id && (x.type || "image") === (item.type || "image"))
    );
    list.unshift(item);
    saveRecent(list);
  }

  function updateRecentAlbum(id, patch) {
    const list = loadRecent();
    let changed = false;
    for (let i = 0; i < list.length; i++) {
      if (list[i].id === id && list[i].type === "album") {
        list[i] = { ...list[i], ...patch };
        changed = true;
      }
    }
    if (changed) saveRecent(list);
  }

  function removeRecent(id, type) {
    const targetType = type || "image";
    const list = loadRecent().filter(
      (x) => !(x.id === id && (x.type || "image") === targetType)
    );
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
      return fmt(t.err_file_too_large, { maxMB: cfg.maxMB || 10 });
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

  function uploadSingleImageXHR(file, ttlValue, extraFields, extraHeaders, onProgress) {
    return new Promise((resolve, reject) => {
      const formData = new FormData();
      formData.append("file", file);
      if (ttlValue) {
        formData.append("expires_in", ttlValue);
      }
      if (extraFields) {
        Object.keys(extraFields).forEach((k) => {
          if (extraFields[k] !== undefined && extraFields[k] !== null) {
            formData.append(k, String(extraFields[k]));
          }
        });
      }

      const xhr = new XMLHttpRequest();
      xhr.open("POST", "/api/images");
      if (extraHeaders) {
        Object.keys(extraHeaders).forEach((k) => {
          xhr.setRequestHeader(k, extraHeaders[k]);
        });
      }

      xhr.upload.addEventListener("progress", (e) => {
        if (e.lengthComputable && onProgress) {
          onProgress(Math.round((e.loaded / e.total) * 100));
        }
      });

      xhr.onload = () => {
        let payload = null;
        try {
          payload = JSON.parse(xhr.responseText);
        } catch {
          // Non-JSON response
        }
        if (xhr.status >= 200 && xhr.status < 300 && payload) {
          resolve(payload);
        } else {
          const msg =
            (payload && payload.message) ||
            fmt(t.err_upload_failed_http, { status: xhr.status });
          reject(new Error(msg));
        }
      };

      xhr.onerror = () => reject(new Error(t.err_network));
      xhr.send(formData);
    });
  }

  // Bind all copy buttons across index, view, and album pages.
  document.addEventListener("click", (e) => {
    const btn = e.target.closest(".copy-btn");
    if (!btn) return;
    const targetId = btn.getAttribute("data-target");
    const input = document.getElementById(targetId);
    if (input) {
      copyText(input.value);
    }
  });

  // Single image view page initialization.
  const viewCard = document.querySelector(".view-card");
  if (viewCard) {
    const expiresEl = document.getElementById("expiresDisplay");
    if (expiresEl && expiresEl.dataset.iso) {
      expiresEl.textContent = formatDateLocal(expiresEl.dataset.iso);
    }

    const imageId = viewCard.dataset.imageId;
    const rec = loadRecent().find(
      (x) => x.id === imageId && (x.type || "image") === "image"
    );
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
          removeRecent(imageId, "image");
          window.location.href = "/";
        } else {
          showToast(t.toast_delete_failed);
        }
      });
    }
    return;
  }

  // Album view page initialization (Grid + Swipeable Lightbox + Owner Management).
  const albumCard = document.querySelector(".album-card");
  if (albumCard) {
    const expiresEl = document.getElementById("expiresDisplay");
    if (expiresEl && expiresEl.dataset.iso) {
      expiresEl.textContent = formatDateLocal(expiresEl.dataset.iso);
    }

    const albumId = albumCard.dataset.albumId;
    const rec = loadRecent().find(
      (x) => x.id === albumId && x.type === "album"
    );
    const ownerToken = rec && rec.delete_token ? rec.delete_token : "";

    const images = readJSONScript("pasteimg-album-images") || [];
    const albumGrid = document.getElementById("albumGrid");
    const lightbox = document.getElementById("lightbox");
    const lightboxStage = document.getElementById("lightboxStage");
    const lightboxImg = document.getElementById("lightboxImg");
    const lightboxCounter = document.getElementById("lightboxCounter");
    const lightboxCaption = document.getElementById("lightboxCaption");
    const lightboxOpenRaw = document.getElementById("lightboxOpenRaw");
    const lightboxClose = document.getElementById("lightboxClose");
    const lightboxPrev = document.getElementById("lightboxPrev");
    const lightboxNext = document.getElementById("lightboxNext");

    let currentIndex = 0;
    let isReordering = false;

    function showLightboxImage(idx) {
      if (!images.length) return;
      currentIndex = (idx + images.length) % images.length;
      const item = images[currentIndex];
      lightboxImg.src = item.raw_url;
      lightboxImg.alt = item.id;
      lightboxCounter.textContent = `${currentIndex + 1} / ${images.length}`;
      lightboxCaption.textContent = `${item.width} × ${item.height} · ${item.size_human} · ${item.mime_type}`;
      lightboxOpenRaw.href = item.raw_url;

      const single = images.length <= 1;
      lightboxPrev.classList.toggle("hidden", single);
      lightboxNext.classList.toggle("hidden", single);
    }

    function openLightbox(idx) {
      if (!lightbox || !images.length || isReordering) return;
      showLightboxImage(idx);
      lightbox.classList.remove("hidden");
      document.body.style.overflow = "hidden";
    }

    function closeLightbox() {
      if (!lightbox) return;
      lightbox.classList.add("hidden");
      document.body.style.overflow = "";
    }

    if (albumGrid) {
      albumGrid.addEventListener("click", (e) => {
        if (e.target.closest(".tile-delete-btn") || e.target.closest(".tile-reorder-btns")) {
          return;
        }
        const tile = e.target.closest(".album-tile");
        if (!tile || isReordering) return;
        const idx = parseInt(tile.dataset.index, 10);
        if (!Number.isNaN(idx)) {
          openLightbox(idx);
        }
      });
    }

    if (lightboxClose) lightboxClose.addEventListener("click", closeLightbox);
    if (lightboxPrev) {
      lightboxPrev.addEventListener("click", (e) => {
        e.stopPropagation();
        showLightboxImage(currentIndex - 1);
      });
    }
    if (lightboxNext) {
      lightboxNext.addEventListener("click", (e) => {
        e.stopPropagation();
        showLightboxImage(currentIndex + 1);
      });
    }
    if (lightboxStage) {
      lightboxStage.addEventListener("click", (e) => {
        if (e.target === lightboxStage) {
          closeLightbox();
        }
      });

      // Mobile / iPad horizontal touch swipe support.
      let touchStartX = 0;
      let touchStartY = 0;
      lightboxStage.addEventListener(
        "touchstart",
        (e) => {
          if (e.touches.length !== 1) return;
          touchStartX = e.touches[0].clientX;
          touchStartY = e.touches[0].clientY;
        },
        { passive: true }
      );
      lightboxStage.addEventListener(
        "touchend",
        (e) => {
          if (e.changedTouches.length !== 1 || images.length <= 1) return;
          const dx = e.changedTouches[0].clientX - touchStartX;
          const dy = e.changedTouches[0].clientY - touchStartY;
          if (Math.abs(dx) > 45 && Math.abs(dx) > Math.abs(dy) * 1.2) {
            if (dx < 0) {
              showLightboxImage(currentIndex + 1);
            } else {
              showLightboxImage(currentIndex - 1);
            }
          }
        },
        { passive: true }
      );
    }

    document.addEventListener("keydown", (e) => {
      if (!lightbox || lightbox.classList.contains("hidden")) return;
      if (e.key === "Escape") {
        closeLightbox();
      } else if (e.key === "ArrowLeft") {
        showLightboxImage(currentIndex - 1);
      } else if (e.key === "ArrowRight") {
        showLightboxImage(currentIndex + 1);
      }
    });

    // Owner-only management controls on /a/{id}.
    if (ownerToken) {
      const ownerBar = document.getElementById("albumOwnerBar");
      const editTitleBtn = document.getElementById("editAlbumTitleBtn");
      const titleText = document.getElementById("albumTitleText");
      const titleEditForm = document.getElementById("albumTitleEditForm");
      const titleEditInput = document.getElementById("albumTitleEditInput");
      const cancelTitleBtn = document.getElementById("cancelAlbumTitleBtn");
      const addPhotosBtn = document.getElementById("addAlbumPhotosBtn");
      const addInput = document.getElementById("albumAddInput");
      const toggleReorderBtn = document.getElementById("toggleReorderBtn");
      const reorderHint = document.getElementById("albumReorderHint");
      const delAlbumBtn = document.getElementById("deleteAlbumBtn");
      const albumProgressWrap = document.getElementById("albumProgressWrap");
      const albumProgressBar = document.getElementById("albumProgressBar");
      const albumProgressText = document.getElementById("albumProgressText");
      const albumErrorBox = document.getElementById("albumErrorBox");

      function showAlbumError(msg) {
        if (!albumErrorBox) return;
        albumErrorBox.textContent = msg;
        albumErrorBox.classList.remove("hidden");
      }

      function clearAlbumError() {
        if (!albumErrorBox) return;
        albumErrorBox.textContent = "";
        albumErrorBox.classList.add("hidden");
      }

      if (ownerBar) ownerBar.classList.remove("hidden");
      if (editTitleBtn) editTitleBtn.classList.remove("hidden");
      if (toggleReorderBtn && images.length < 2) {
        toggleReorderBtn.classList.add("hidden");
      }
      if (addPhotosBtn && images.length >= (cfg.maxAlbumImages || 20)) {
        addPhotosBtn.disabled = true;
      }

      // 1. Delete entire album.
      if (delAlbumBtn) {
        delAlbumBtn.addEventListener("click", async () => {
          if (!confirm(t.confirm_delete_album)) return;
          const res = await fetch("/api/albums/" + encodeURIComponent(albumId), {
            method: "DELETE",
            headers: { "X-Delete-Token": ownerToken },
          });
          if (res.ok || res.status === 404) {
            removeRecent(albumId, "album");
            window.location.href = "/";
          } else {
            showToast(t.toast_delete_failed);
          }
        });
      }

      // 2. Edit album title inline.
      if (editTitleBtn && titleEditForm && titleEditInput && cancelTitleBtn) {
        editTitleBtn.addEventListener("click", () => {
          titleEditForm.classList.remove("hidden");
          editTitleBtn.classList.add("hidden");
          titleEditInput.focus();
          titleEditInput.select();
        });
        cancelTitleBtn.addEventListener("click", () => {
          titleEditForm.classList.add("hidden");
          editTitleBtn.classList.remove("hidden");
        });
        titleEditForm.addEventListener("submit", async (e) => {
          e.preventDefault();
          const newTitle = titleEditInput.value.trim();
          const res = await fetch("/api/albums/" + encodeURIComponent(albumId), {
            method: "PATCH",
            headers: {
              "Content-Type": "application/json",
              "X-Delete-Token": ownerToken,
            },
            body: JSON.stringify({ title: newTitle }),
          });
          if (res.ok) {
            const payload = await res.json();
            titleText.textContent = payload.title || albumId;
            albumCard.dataset.albumTitle = payload.title || "";
            updateRecentAlbum(albumId, { title: payload.title || "" });
            titleEditForm.classList.add("hidden");
            editTitleBtn.classList.remove("hidden");
            showToast(t.toast_title_updated);
          } else {
            showToast(t.toast_update_failed);
          }
        });
      }

      // 3. Delete single photo in album.
      if (albumGrid) {
        albumGrid.querySelectorAll(".tile-delete-btn").forEach((btn) => {
          btn.classList.remove("hidden");
          btn.addEventListener("click", async (e) => {
            e.stopPropagation();
            if (!confirm(t.confirm_delete_short)) return;
            const imgId = btn.dataset.imageId;
            const res = await fetch(
              `/api/albums/${encodeURIComponent(albumId)}/images/${encodeURIComponent(imgId)}`,
              {
                method: "DELETE",
                headers: { "X-Delete-Token": ownerToken },
              }
            );
            if (res.ok || res.status === 404) {
              updateRecentAlbum(albumId, { count: Math.max(0, images.length - 1) });
              window.location.reload();
            } else {
              showToast(t.toast_delete_failed);
            }
          });
        });
      }

      // 4. Add more photos to existing album (file picker or drag & drop).
      async function addMorePhotos(fileList) {
        const files = Array.from(fileList || []).filter(Boolean);
        if (!files.length) return;
        clearAlbumError();

        const maxImages = cfg.maxAlbumImages || 20;
        const remaining = maxImages - images.length;
        if (remaining <= 0) {
          showAlbumError(fmt(t.err_album_full, { max: maxImages }));
          return;
        }

        const validFiles = [];
        for (let i = 0; i < files.length; i++) {
          if (validFiles.length >= remaining) {
            showAlbumError(fmt(t.err_album_full, { max: maxImages }));
            break;
          }
          const errMsg = await validateFile(files[i]);
          if (errMsg) {
            showAlbumError(errMsg);
            continue;
          }
          validFiles.push(files[i]);
        }
        if (!validFiles.length) return;

        albumProgressWrap.classList.remove("hidden");
        albumProgressBar.style.width = "0%";
        albumProgressText.textContent = t.uploading_text;

        try {
          const total = validFiles.length;
          let added = 0;
          for (let i = 0; i < total; i++) {
            await uploadSingleImageXHR(
              validFiles[i],
              null,
              { album_id: albumId, sort_order: images.length + i },
              { "X-Album-Token": ownerToken },
              (pct) => {
                const overall = Math.round(((i + pct / 100) / total) * 100);
                albumProgressBar.style.width = overall + "%";
                albumProgressText.textContent = fmt(t.album_uploading_progress, {
                  cur: i + 1,
                  total,
                  pct,
                });
              }
            );
            added++;
          }
          updateRecentAlbum(albumId, { count: images.length + added });
          showToast(t.toast_photo_added);
          window.location.reload();
        } catch (err) {
          albumProgressWrap.classList.add("hidden");
          showAlbumError(err.message);
        }
      }

      if (addPhotosBtn && addInput) {
        addPhotosBtn.addEventListener("click", () => addInput.click());
        addInput.addEventListener("change", () => {
          if (addInput.files && addInput.files.length > 0) {
            addMorePhotos(addInput.files);
            addInput.value = "";
          }
        });
      }

      ["dragenter", "dragover"].forEach((ev) => {
        albumCard.addEventListener(ev, (e) => {
          if (isReordering) return;
          if (e.dataTransfer && Array.from(e.dataTransfer.types || []).includes("Files")) {
            e.preventDefault();
            albumCard.classList.add("drag-over");
          }
        });
      });
      ["dragleave", "drop"].forEach((ev) => {
        albumCard.addEventListener(ev, (e) => {
          albumCard.classList.remove("drag-over");
          if (ev === "drop" && !isReordering && e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files.length > 0) {
            e.preventDefault();
            addMorePhotos(e.dataTransfer.files);
          }
        });
      });

      // 5. Reorder images (desktop drag & drop + mobile left/right buttons).
      if (toggleReorderBtn && albumGrid) {
        let dragSrcEl = null;

        function setReorderMode(active) {
          isReordering = active;
          albumGrid.classList.toggle("reordering", active);
          if (reorderHint) reorderHint.classList.toggle("hidden", !active);
          toggleReorderBtn.textContent = active
            ? t.album_reorder_done_btn
            : t.album_reorder_mode_btn;
          toggleReorderBtn.classList.toggle("btn-primary", active);
          toggleReorderBtn.classList.toggle("btn-secondary", !active);

          albumGrid.querySelectorAll(".album-tile-wrap").forEach((wrap) => {
            wrap.draggable = active;
            const btns = wrap.querySelector(".tile-reorder-btns");
            if (btns) btns.classList.toggle("hidden", !active);
          });
        }

        albumGrid.querySelectorAll(".album-tile-wrap").forEach((wrap) => {
          const leftBtn = wrap.querySelector(".tile-move-left");
          const rightBtn = wrap.querySelector(".tile-move-right");
          if (leftBtn) {
            leftBtn.addEventListener("click", (e) => {
              e.stopPropagation();
              const prev = wrap.previousElementSibling;
              if (prev) albumGrid.insertBefore(wrap, prev);
            });
          }
          if (rightBtn) {
            rightBtn.addEventListener("click", (e) => {
              e.stopPropagation();
              const next = wrap.nextElementSibling;
              if (next) albumGrid.insertBefore(next, wrap);
            });
          }

          wrap.addEventListener("dragstart", (e) => {
            if (!isReordering) return;
            dragSrcEl = wrap;
            wrap.classList.add("dragging");
            e.dataTransfer.effectAllowed = "move";
          });
          wrap.addEventListener("dragend", () => {
            wrap.classList.remove("dragging");
            dragSrcEl = null;
          });
          wrap.addEventListener("dragover", (e) => {
            if (!isReordering || !dragSrcEl || dragSrcEl === wrap) return;
            e.preventDefault();
            const rect = wrap.getBoundingClientRect();
            const after = e.clientX > rect.left + rect.width / 2;
            if (after) {
              albumGrid.insertBefore(dragSrcEl, wrap.nextElementSibling);
            } else {
              albumGrid.insertBefore(dragSrcEl, wrap);
            }
          });
        });

        toggleReorderBtn.addEventListener("click", async () => {
          if (!isReordering) {
            setReorderMode(true);
            return;
          }
          const orderedIDs = Array.from(
            albumGrid.querySelectorAll(".album-tile-wrap")
          ).map((el) => el.dataset.imageId);

          const res = await fetch(
            `/api/albums/${encodeURIComponent(albumId)}/order`,
            {
              method: "PATCH",
              headers: {
                "Content-Type": "application/json",
                "X-Delete-Token": ownerToken,
              },
              body: JSON.stringify({ image_ids: orderedIDs }),
            }
          );
          if (res.ok) {
            showToast(t.toast_order_saved);
            window.location.reload();
          } else {
            showToast(t.toast_update_failed);
            setReorderMode(false);
          }
        });
      }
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
  const modeSingleBtn = document.getElementById("modeSingleBtn");
  const modeAlbumBtn = document.getElementById("modeAlbumBtn");
  const albumQueueSection = document.getElementById("albumQueueSection");
  const albumTitleInput = document.getElementById("albumTitleInput");
  const albumQueueCount = document.getElementById("albumQueueCount");
  const albumQueueGrid = document.getElementById("albumQueueGrid");
  const albumClearBtn = document.getElementById("albumClearBtn");
  const albumUploadBtn = document.getElementById("albumUploadBtn");
  const dropIcon = document.getElementById("dropIcon");
  const dropTitle = document.getElementById("dropTitle");
  const dropSubPrefix = document.getElementById("dropSubPrefix");
  const dropSubAction = document.getElementById("dropSubAction");
  const uploadActions = document.getElementById("uploadActions");

  if (!dropZone || !fileInput) return;

  let uploadMode = "single"; // "single" | "album"
  let albumQueue = []; // [{ file, previewUrl }]
  let isUploadingAlbum = false;

  function setMode(mode) {
    uploadMode = mode === "album" ? "album" : "single";
    const isAlbum = uploadMode === "album";
    if (modeSingleBtn && modeAlbumBtn) {
      modeSingleBtn.classList.toggle("active", !isAlbum);
      modeSingleBtn.setAttribute("aria-selected", String(!isAlbum));
      modeAlbumBtn.classList.toggle("active", isAlbum);
      modeAlbumBtn.setAttribute("aria-selected", String(isAlbum));
    }
    if (dropIcon) dropIcon.textContent = isAlbum ? "🖼️" : "📋";
    if (dropTitle) {
      dropTitle.textContent = isAlbum
        ? t.album_drop_title || "拖曳多張圖片到此處建立相簿"
        : t.drop_title || "直接貼上圖片（Ctrl+V / Cmd+V）";
    }
    if (dropSubPrefix) {
      dropSubPrefix.textContent = isAlbum
        ? t.album_drop_sub_prefix || "或 "
        : t.drop_sub_prefix || "或將圖片拖曳到此處，或 ";
    }
    if (dropSubAction) {
      dropSubAction.textContent = isAlbum
        ? t.album_drop_sub_action || "點擊選擇多張檔案"
        : t.drop_sub_action || "點擊選擇檔案";
    }
    if (uploadActions) {
      uploadActions.classList.toggle("hidden", isAlbum);
    }
    renderAlbumQueue();
  }

  if (modeSingleBtn) {
    modeSingleBtn.addEventListener("click", () => setMode("single"));
  }
  if (modeAlbumBtn) {
    modeAlbumBtn.addEventListener("click", () => setMode("album"));
  }

  function showError(msg) {
    errorBox.textContent = msg;
    errorBox.classList.remove("hidden");
  }

  function clearError() {
    errorBox.textContent = "";
    errorBox.classList.add("hidden");
  }

  async function uploadFile(file) {
    clearError();
    progressWrap.classList.remove("hidden");
    progressBar.style.width = "0%";
    progressText.textContent = t.uploading_text;

    try {
      const payload = await uploadSingleImageXHR(
        file,
        ttlSelect ? ttlSelect.value : "7d",
        null,
        null,
        (pct) => {
          progressBar.style.width = pct + "%";
          progressText.textContent = fmt(t.uploading_progress, { pct });
        }
      );
      progressWrap.classList.add("hidden");
      renderResult(payload);
      addRecent({ ...payload, type: "image" });
      renderRecent();
      showToast(t.toast_upload_success);
    } catch (err) {
      progressWrap.classList.add("hidden");
      showError(err.message);
    }
  }

  let queueDragIdx = -1;

  function renderAlbumQueue() {
    if (!albumQueueSection || !albumQueueGrid || !albumQueueCount) return;
    const maxImages = cfg.maxAlbumImages || 20;
    const show = uploadMode === "album" || albumQueue.length > 0;
    albumQueueSection.classList.toggle("hidden", !show);
    albumQueueCount.textContent = `${albumQueue.length} / ${maxImages}`;
    if (albumUploadBtn) {
      albumUploadBtn.disabled = albumQueue.length === 0 || isUploadingAlbum;
    }

    albumQueueGrid.innerHTML = "";
    albumQueue.forEach((entry, idx) => {
      const card = document.createElement("div");
      card.className = "queue-thumb-card";
      card.draggable = true;

      card.addEventListener("dragstart", (e) => {
        queueDragIdx = idx;
        card.classList.add("dragging");
        e.dataTransfer.effectAllowed = "move";
      });
      card.addEventListener("dragend", () => {
        card.classList.remove("dragging");
        queueDragIdx = -1;
      });
      card.addEventListener("dragover", (e) => {
        if (queueDragIdx < 0 || queueDragIdx === idx) return;
        e.preventDefault();
      });
      card.addEventListener("drop", (e) => {
        if (queueDragIdx < 0 || queueDragIdx === idx) return;
        e.preventDefault();
        const moved = albumQueue.splice(queueDragIdx, 1)[0];
        albumQueue.splice(idx, 0, moved);
        queueDragIdx = -1;
        renderAlbumQueue();
      });

      const img = document.createElement("img");
      img.src = entry.previewUrl;
      img.alt = entry.file.name || `image-${idx + 1}`;

      const removeBtn = document.createElement("button");
      removeBtn.type = "button";
      removeBtn.className = "queue-remove-btn";
      removeBtn.textContent = "×";
      removeBtn.setAttribute("aria-label", t.delete_btn);
      removeBtn.addEventListener("click", () => {
        URL.revokeObjectURL(entry.previewUrl);
        albumQueue.splice(idx, 1);
        renderAlbumQueue();
      });

      card.appendChild(img);
      card.appendChild(removeBtn);

      if (albumQueue.length > 1) {
        const moveBar = document.createElement("div");
        moveBar.className = "queue-move-bar";

        const leftBtn = document.createElement("button");
        leftBtn.type = "button";
        leftBtn.className = "queue-move-btn";
        leftBtn.textContent = "←";
        leftBtn.disabled = idx === 0;
        leftBtn.setAttribute("aria-label", t.album_move_left_btn);
        leftBtn.addEventListener("click", () => {
          if (idx <= 0) return;
          const tmp = albumQueue[idx - 1];
          albumQueue[idx - 1] = albumQueue[idx];
          albumQueue[idx] = tmp;
          renderAlbumQueue();
        });

        const rightBtn = document.createElement("button");
        rightBtn.type = "button";
        rightBtn.className = "queue-move-btn";
        rightBtn.textContent = "→";
        rightBtn.disabled = idx === albumQueue.length - 1;
        rightBtn.setAttribute("aria-label", t.album_move_right_btn);
        rightBtn.addEventListener("click", () => {
          if (idx >= albumQueue.length - 1) return;
          const tmp = albumQueue[idx + 1];
          albumQueue[idx + 1] = albumQueue[idx];
          albumQueue[idx] = tmp;
          renderAlbumQueue();
        });

        moveBar.appendChild(leftBtn);
        moveBar.appendChild(rightBtn);
        card.appendChild(moveBar);
      }

      albumQueueGrid.appendChild(card);
    });
  }

  function clearAlbumQueue() {
    albumQueue.forEach((entry) => URL.revokeObjectURL(entry.previewUrl));
    albumQueue = [];
    if (albumTitleInput) albumTitleInput.value = "";
    renderAlbumQueue();
  }

  async function addFilesToAlbumQueue(files) {
    clearError();
    const maxImages = cfg.maxAlbumImages || 20;
    for (let i = 0; i < files.length; i++) {
      if (albumQueue.length >= maxImages) {
        showError(fmt(t.err_album_full, { max: maxImages }));
        break;
      }
      const file = files[i];
      const errMsg = await validateFile(file);
      if (errMsg) {
        showError(errMsg);
        continue;
      }
      albumQueue.push({
        file,
        previewUrl: URL.createObjectURL(file),
      });
    }
    renderAlbumQueue();
  }

  async function handleFiles(fileList) {
    const files = Array.from(fileList || []).filter(Boolean);
    if (files.length === 0) return;

    if (uploadMode === "album" || files.length > 1) {
      if (uploadMode !== "album") {
        setMode("album");
      }
      await addFilesToAlbumQueue(files);
      return;
    }

    clearError();
    const errMsg = await validateFile(files[0]);
    if (errMsg) {
      showError(errMsg);
      return;
    }
    await uploadFile(files[0]);
  }

  async function uploadAlbum() {
    if (albumQueue.length === 0 || isUploadingAlbum) return;
    isUploadingAlbum = true;
    clearError();
    renderAlbumQueue();

    progressWrap.classList.remove("hidden");
    progressBar.style.width = "0%";
    progressText.textContent = t.uploading_text;

    try {
      const createRes = await fetch("/api/albums", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          title: albumTitleInput ? albumTitleInput.value.trim() : "",
          expires_in: ttlSelect ? ttlSelect.value : "7d",
        }),
      });
      const album = await createRes.json().catch(() => null);
      if (!createRes.ok || !album) {
        throw new Error(
          (album && album.message) ||
            fmt(t.err_upload_failed_http, { status: createRes.status })
        );
      }

      let coverThumb = "";
      let uploadedCount = 0;
      const total = albumQueue.length;

      for (let i = 0; i < total; i++) {
        const entry = albumQueue[i];
        const uploaded = await uploadSingleImageXHR(
          entry.file,
          ttlSelect ? ttlSelect.value : "7d",
          { album_id: album.id, sort_order: i },
          { "X-Album-Token": album.delete_token },
          (pct) => {
            const overall = Math.round(((i + pct / 100) / total) * 100);
            progressBar.style.width = overall + "%";
            progressText.textContent = fmt(t.album_uploading_progress, {
              cur: i + 1,
              total,
              pct,
            });
          }
        );
        if (!coverThumb) {
          coverThumb = uploaded.thumb_url || uploaded.raw_url;
        }
        uploadedCount++;
      }

      addRecent({
        type: "album",
        id: album.id,
        title: album.title,
        url: album.url,
        raw_url: coverThumb,
        count: uploadedCount,
        expires_at: album.expires_at,
        delete_token: album.delete_token,
      });

      clearAlbumQueue();
      progressWrap.classList.add("hidden");
      showToast(t.toast_album_uploaded);
      window.location.href = album.url;
    } catch (err) {
      progressWrap.classList.add("hidden");
      showError(err.message);
    } finally {
      isUploadingAlbum = false;
      renderAlbumQueue();
    }
  }

  if (albumClearBtn) {
    albumClearBtn.addEventListener("click", clearAlbumQueue);
  }
  if (albumUploadBtn) {
    albumUploadBtn.addEventListener("click", uploadAlbum);
  }

  function renderResult(data) {
    document.getElementById("resultPreview").src = data.thumb_url || data.raw_url;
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
      const isAlbum = item.type === "album";
      const li = document.createElement("li");
      li.className = "recent-item";

      const left = document.createElement("div");
      left.className = "recent-left";

      const thumb = document.createElement("img");
      thumb.className = "recent-thumb";
      thumb.src = item.thumb_url || item.raw_url || "";
      thumb.alt = item.id;

      const info = document.createElement("div");
      info.className = "recent-info";

      const link = document.createElement("a");
      link.className = "recent-link";
      link.href = item.url;
      link.target = "_blank";
      link.rel = "noopener";
      if (isAlbum) {
        const badge = document.createElement("span");
        badge.className = "recent-badge";
        badge.textContent = t.album_badge;
        link.appendChild(badge);
        link.appendChild(document.createTextNode(item.title || item.url));
      } else {
        link.textContent = item.url;
      }

      const sub = document.createElement("div");
      sub.className = "recent-sub";
      if (isAlbum) {
        sub.textContent = `${item.count || 0} · ${t.expires_prefix}${formatDateLocal(item.expires_at)}`;
      } else {
        sub.textContent = `${item.width}×${item.height} · ${t.expires_prefix}${formatDateLocal(item.expires_at)}`;
      }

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
          const confirmMsg = isAlbum ? t.confirm_delete_album : t.confirm_delete_short;
          if (!confirm(confirmMsg)) return;
          const endpoint = isAlbum
            ? "/api/albums/" + encodeURIComponent(item.id)
            : "/api/images/" + encodeURIComponent(item.id);
          const res = await fetch(endpoint, {
            method: "DELETE",
            headers: { "X-Delete-Token": item.delete_token },
          });
          if (res.ok || res.status === 404) {
            removeRecent(item.id, isAlbum ? "album" : "image");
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

  // Dedicated clipboard paste button (mobile / iPad friendly — single-image mode only).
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
        const foundFiles = [];
        for (let i = 0; i < items.length; i++) {
          const item = items[i];
          const imageType =
            item.types.find((type) => ALLOWED_TYPES.has(type)) ||
            item.types.find((type) => type.startsWith("image/"));
          if (imageType) {
            const blob = await item.getType(imageType);
            const ext = imageType.split("/")[1] || "png";
            foundFiles.push(new File([blob], "clipboard." + ext, { type: imageType }));
          }
        }
        if (foundFiles.length > 0) {
          handleFiles(foundFiles);
          return;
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
    if (fileInput.files && fileInput.files.length > 0) {
      handleFiles(fileInput.files);
      fileInput.value = "";
    }
  });

  // Drag & drop support (single or multiple images).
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
    const files = e.dataTransfer && e.dataTransfer.files;
    if (files && files.length > 0) {
      handleFiles(files);
    }
  });

  // Global clipboard paste support (Ctrl+V / Cmd+V) — single-image mode only.
  document.addEventListener("paste", (e) => {
    if (uploadMode !== "single") return;
    const items = e.clipboardData && e.clipboardData.items;
    if (!items) return;
    for (let i = 0; i < items.length; i++) {
      if (items[i].type && items[i].type.startsWith("image/")) {
        const file = items[i].getAsFile();
        if (file) {
          e.preventDefault();
          handleFiles([file]);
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
