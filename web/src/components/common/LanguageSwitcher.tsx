import React from 'react';
import { useTranslation } from 'react-i18next';
import { ChevronDownIcon, GlobeAltIcon } from '@heroicons/react/24/outline';
import { LANGUAGE_STORAGE_KEY } from '../../i18n/language';

interface LanguageOption {
  code: string;
  name: string;
  nativeName: string;
}

const languageOptions: LanguageOption[] = [
  {
    code: 'en',
    name: 'English',
    nativeName: 'English',
  },
  {
    code: 'zh-CN',
    name: 'Chinese (Simplified)',
    nativeName: '简体中文',
  },
  {
    code: 'zh-TW',
    name: 'Chinese (Traditional)',
    nativeName: '繁體中文',
  },
];

/** 语言下拉框在 sm 以下（仅图标）与 sm 及以上两个断点各自的固定宽度类，避免切换语言时宽度变化。 */
const languageSelectWidth = 'w-11 sm:w-36';

const LanguageSwitcher: React.FC = () => {
  const { i18n, t } = useTranslation();

  const handleLanguageChange = (languageCode: string) => {
    void i18n.changeLanguage(languageCode);
    localStorage.setItem(LANGUAGE_STORAGE_KEY, languageCode);
  };

  const currentLanguage = i18n.language;

  return (
    <div className="relative inline-block">
      <select
        aria-label={t('language.switchLanguage')}
        value={currentLanguage}
        onChange={(e) => handleLanguageChange(e.target.value)}
        className={`header-control appearance-none pl-0 pr-0 text-transparent dark:text-transparent sm:pl-9 sm:pr-8 sm:text-gray-700 sm:dark:text-gray-100 ${languageSelectWidth}`}
      >
        {languageOptions.map((language) => (
          <option
            key={language.code}
            value={language.code}
            className="bg-white text-gray-900 dark:bg-gray-800 dark:text-gray-100"
          >
            {language.nativeName}
          </option>
        ))}
      </select>
      <GlobeAltIcon
        aria-hidden="true"
        className="pointer-events-none absolute left-1/2 top-1/2 h-5 w-5 -translate-x-1/2 -translate-y-1/2 text-gray-700 sm:left-3 sm:translate-x-0 dark:text-gray-300"
      />
      <ChevronDownIcon
        aria-hidden="true"
        className="pointer-events-none absolute right-2 top-1/2 hidden sm:block h-5 w-5 -translate-y-1/2 text-gray-700 dark:text-gray-300"
      />
    </div>
  );
};

export default LanguageSwitcher;