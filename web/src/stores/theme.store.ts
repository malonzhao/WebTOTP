/** 按系统配色偏好给 html 元素设置 light 或 dark 类。 */
export const applyThemeClass = () => {
  if (typeof window === 'undefined' || typeof document === 'undefined') {
    return;
  }

  const isDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
  document.documentElement.classList.remove('light', 'dark');

  if (isDark) {
    document.documentElement.classList.add('dark');
  } else {
    document.documentElement.classList.add('light');
  }
};

if (typeof window !== 'undefined') {
  applyThemeClass();
  window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', applyThemeClass);
}
