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

/** 语言下拉框的固定宽度类，避免切换语言时宽度变化。 */
const languageSelectWidth = 'w-36';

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
        className={`header-control appearance-none pl-9 pr-8 ${languageSelectWidth}`}
      >
        {languageOptions.map((language) => (
          <option key={language.code} value={language.code}>
            {language.nativeName}
          </option>
        ))}
      </select>
      <GlobeAltIcon
        aria-hidden="true"
        className="pointer-events-none absolute left-3 top-1/2 h-5 w-5 -translate-y-1/2 text-gray-700 dark:text-gray-300"
      />
      <ChevronDownIcon
        aria-hidden="true"
        className="pointer-events-none absolute right-2 top-1/2 h-5 w-5 -translate-y-1/2 text-gray-700 dark:text-gray-300"
      />
    </div>
  );
};

export default LanguageSwitcher;