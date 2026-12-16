// Applies the saved (or system) colour theme and language before first paint
// to avoid a flash of the wrong theme. Loaded as a same-origin script because
// the Content-Security-Policy forbids inline scripts. Keep the storage keys in
// sync with src/lib/theme.tsx and src/i18n/index.ts.
;(function () {
  var root = document.documentElement
  try {
    var theme = localStorage.getItem('kpivia-theme')
    var dark =
      theme === 'dark' ||
      (theme !== 'light' && window.matchMedia('(prefers-color-scheme: dark)').matches)
    root.classList.toggle('dark', dark)
    var lang = localStorage.getItem('kpivia-language')
    if (lang && /^[a-z]{2,3}(-[A-Za-z0-9]+)*$/.test(lang)) root.lang = lang
  } catch {
    // Storage can be unavailable (privacy modes); fall back to the defaults.
  }
})()
