/** 主题偏好在 localStorage 中的键。 */
export const THEME_STORAGE_KEY = 'webtotp-theme';

/** 主题偏好：跟随系统、浅色或深色。 */
export type ThemeMode = 'system' | 'light' | 'dark';

const darkQuery = '(prefers-color-scheme: dark)';
const listeners = new Set<() => void>();
let memoryMode: ThemeMode | null = null;

/** 把存储中的原始值解析为主题偏好，仅 light 与 dark 有效，其余视为跟随系统。 */
export const parseThemeMode = (value: unknown): ThemeMode =>
  value === 'light' || value === 'dark' ? value : 'system';

/** 由主题偏好与系统是否深色得出实际生效的主题。 */
export const resolveTheme = (mode: ThemeMode, systemDark: boolean): 'light' | 'dark' =>
  mode === 'system' ? (systemDark ? 'dark' : 'light') : mode;

/** 按生效主题给 html 元素切换 dark 类并设置 color-scheme。 */
const applyTheme = (isDark: boolean) => {
  const root = document.documentElement;
  root.classList.toggle('dark', isDark);
  root.style.colorScheme = isDark ? 'dark' : 'light';
};

/** 按当前偏好与系统配色重新应用主题。 */
const applyCurrentTheme = () => {
  const systemDark = window.matchMedia(darkQuery).matches;
  applyTheme(resolveTheme(getThemeMode(), systemDark) === 'dark');
};

/** 通知所有主题偏好订阅者。 */
const notify = () => {
  listeners.forEach(listener => listener());
};

/** 读取当前主题偏好；localStorage 不可用时退回本页内存中的偏好或跟随系统。 */
export const getThemeMode = (): ThemeMode => {
  try {
    return parseThemeMode(localStorage.getItem(THEME_STORAGE_KEY));
  } catch {
    return memoryMode ?? 'system';
  }
};

/** 保存主题偏好并立即应用到当前页，存储失败时仅在本页生效。 */
export const setThemeMode = (mode: ThemeMode) => {
  try {
    if (mode === 'system') localStorage.removeItem(THEME_STORAGE_KEY);
    else localStorage.setItem(THEME_STORAGE_KEY, mode);
    memoryMode = null;
  } catch {
    memoryMode = mode;
  }
  applyCurrentTheme();
  notify();
};

/** 订阅主题偏好变化，返回取消订阅的函数，供 useSyncExternalStore 使用。 */
export const subscribeThemeMode = (listener: () => void): (() => void) => {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
};

/** 应用当前主题并跟随系统配色与其他标签页的偏好变化，返回取消全部监听的函数。 */
export const startThemeSync = (): (() => void) => {
  const media = window.matchMedia(darkQuery);
  const onSystemChange = () => {
    if (getThemeMode() === 'system') applyCurrentTheme();
  };
  const onStorage = (event: StorageEvent) => {
    if (event.key !== null && event.key !== THEME_STORAGE_KEY) return;
    applyCurrentTheme();
    notify();
  };
  applyCurrentTheme();
  media.addEventListener('change', onSystemChange);
  window.addEventListener('storage', onStorage);
  return () => {
    media.removeEventListener('change', onSystemChange);
    window.removeEventListener('storage', onStorage);
  };
};
