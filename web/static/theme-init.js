(function () {
  try {
    var t = localStorage.getItem("pasteimg_theme_v1");
    if (t === "light" || t === "dark") {
      document.documentElement.dataset.theme = t;
    }
  } catch (e) {
    // Ignore storage access errors.
  }
})();
