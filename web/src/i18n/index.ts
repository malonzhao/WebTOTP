import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';

import en from './locales/en.json';
import zhCN from './locales/zh-CN.json';
import zhTW from './locales/zh-TW.json';
import { bindDocumentLanguage, detectLanguage, LANGUAGE_STORAGE_KEY, SUPPORTED_LANGUAGES, type SupportedLanguage } from './language';

/** 各语言的翻译资源。 */
const resources = {
  en: {
    translation: en,
  },
  'zh-CN': {
    translation: zhCN,
  },
  'zh-TW': {
    translation: zhTW,
  },
};

/** 返回已保存的语言选择，没有时按浏览器偏好语言列表推断。 */
const initialLanguage = (): SupportedLanguage => {
  if (typeof window === 'undefined') return 'en';
  const languages = navigator.languages?.length ? navigator.languages : [navigator.language || ''];
  return detectLanguage(localStorage.getItem(LANGUAGE_STORAGE_KEY), languages);
};

void i18n
  .use(initReactI18next)
  .init({
    resources,
    lng: initialLanguage(),
    fallbackLng: 'en',
    supportedLngs: [...SUPPORTED_LANGUAGES],
    defaultNS: 'translation',
    interpolation: {
      escapeValue: false,
    },
    react: {
      useSuspense: false,
    },
  });

if (typeof document !== 'undefined') {
  bindDocumentLanguage(i18n);
}

export default i18n;
