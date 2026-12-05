(function () {
  try {
    var saved = null;
    try {
      saved = localStorage.getItem('webtotp-theme');
    } catch {
      saved = null;
    }
    var isDark = saved === 'light' || saved === 'dark'
      ? saved === 'dark'
      : window.matchMedia('(prefers-color-scheme: dark)').matches;
    document.documentElement.classList.toggle('dark', isDark);
    document.documentElement.style.colorScheme = isDark ? 'dark' : 'light';
  } catch {
    return;
  }
})();
