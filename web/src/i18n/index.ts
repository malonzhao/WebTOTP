import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';

import en from './locales/en.json';
import zhCN from './locales/zh-CN.json';
import zhTW from './locales/zh-TW.json';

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

/** 旧版 IE 在 navigator 上提供的语言字段。 */
type LegacyNavigator = Navigator & { userLanguage?: string };

/** 返回已保存的语言偏好，没有时按浏览器语言推断，默认 en。 */
const getBrowserLanguage = () => {
  if (typeof window === 'undefined') return 'en';
  
  const browserLang = navigator.language || (navigator as LegacyNavigator).userLanguage || '';
  const savedLang = localStorage.getItem('i18nextLng');
  
  if (savedLang && ['en', 'zh-CN', 'zh-TW'].includes(savedLang)) {
    return savedLang;
  }
  
  if (browserLang.startsWith('zh')) {
    if (browserLang === 'zh-TW' || browserLang === 'zh-HK' || browserLang === 'zh-MO') {
      return 'zh-TW';
    }
    return 'zh-CN';
  }
  
  return 'en';
};

void i18n
  .use(initReactI18next)
  .init({
    resources,
    lng: getBrowserLanguage(),
    fallbackLng: 'en',
    supportedLngs: ['en', 'zh-CN', 'zh-TW'],
    defaultNS: 'translation',
    interpolation: {
      escapeValue: false,
    },
    react: {
      useSuspense: false,
    },
  });

export default i18n;
