(function () {
  try {
    var mode = localStorage.getItem('money.theme') || 'dark';
    var resolved =
      mode === 'system'
        ? window.matchMedia('(prefers-color-scheme: dark)').matches
          ? 'dark'
          : 'light'
        : mode;
    var root = document.documentElement;
    root.classList.remove('dark', 'light');
    root.classList.add(resolved === 'light' ? 'light' : 'dark');
    var meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.setAttribute('content', resolved === 'light' ? '#f1f5f9' : '#0f172a');
  } catch (e) {}
})();
