const darkQuery = '(prefers-color-scheme: dark)';

/** 按系统配色偏好给 html 元素切换 dark 类并设置 color-scheme。 */
const applyTheme = (isDark: boolean) => {
  const root = document.documentElement;
  root.classList.toggle('dark', isDark);
  root.style.colorScheme = isDark ? 'dark' : 'light';
};

/** 应用当前系统主题并监听其变化，返回取消监听的函数。 */
export const startThemeSync = (): (() => void) => {
  const media = window.matchMedia(darkQuery);
  const onChange = (event: MediaQueryListEvent) => applyTheme(event.matches);
  applyTheme(media.matches);
  media.addEventListener('change', onChange);
  return () => media.removeEventListener('change', onChange);
};
