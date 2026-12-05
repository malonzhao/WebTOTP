/** 界面支持的语言。 */
export const SUPPORTED_LANGUAGES = ['en', 'zh-CN', 'zh-TW'] as const;

/** 界面支持的语言代码。 */
export type SupportedLanguage = (typeof SUPPORTED_LANGUAGES)[number];

/** localStorage 中保存用户显式选择语言的键。 */
export const LANGUAGE_STORAGE_KEY = 'i18nextLng';

/** 判断取值是否为界面支持的语言。 */
export function isSupportedLanguage(value: unknown): value is SupportedLanguage {
  return typeof value === 'string' && (SUPPORTED_LANGUAGES as readonly string[]).includes(value);
}

/** 把单个浏览器语言标签映射为支持的语言，无法映射时返回 null。 */
function matchLanguage(tag: string): SupportedLanguage | null {
  const normalized = tag.trim().toLowerCase().replace(/_/g, '-');
  if (/^zh-hant(-|$)/.test(normalized) || /^zh-(tw|hk|mo)(-|$)/.test(normalized)) return 'zh-TW';
  if (/^zh(-|$)/.test(normalized)) return 'zh-CN';
  if (/^en(-|$)/.test(normalized)) return 'en';
  return null;
}

/** 按已保存的选择与浏览器偏好语言列表决定界面语言，都不匹配时为 en。 */
export function detectLanguage(saved: string | null, languages: readonly string[]): SupportedLanguage {
  if (isSupportedLanguage(saved)) return saved;
  for (const tag of languages) {
    const match = matchLanguage(tag);
    if (match) return match;
  }
  return 'en';
}

/** 让页面根元素的 lang 属性始终跟随 i18n 实例的当前语言。 */
export function bindDocumentLanguage(instance: {
  language: string;
  on: (event: 'languageChanged', callback: (language: string) => void) => unknown;
}): void {
  const apply = (language: string) => {
    if (language) document.documentElement.lang = language;
  };
  instance.on('languageChanged', apply);
  apply(instance.language);
}
