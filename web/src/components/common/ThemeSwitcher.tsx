import React, { useSyncExternalStore } from 'react';
import type { ComponentType, KeyboardEvent, SVGProps } from 'react';
import { useTranslation } from 'react-i18next';
import { Listbox, ListboxButton, ListboxOption, ListboxOptions } from '@headlessui/react';
import { CheckIcon, ComputerDesktopIcon, MoonIcon, SunIcon } from '@heroicons/react/24/outline';
import { getThemeMode, setThemeMode, subscribeThemeMode } from '../../theme';
import type { ThemeMode } from '../../theme';

/** 主题模式在列表中的展示项。 */
interface ThemeOption {
  mode: ThemeMode;
  Icon: ComponentType<SVGProps<SVGSVGElement>>;
}

const themeOptions: ThemeOption[] = [
  { mode: 'system', Icon: ComputerDesktopIcon },
  { mode: 'light', Icon: SunIcon },
  { mode: 'dark', Icon: MoonIcon },
];

/** 主题模式到界面文案的映射函数，key 保持字面量。 */
function useModeLabels(): Record<ThemeMode, string> {
  const { t } = useTranslation();
  return { system: t('theme.system'), light: t('theme.light'), dark: t('theme.dark') };
}

/** 让主题按钮在按下 Enter 时与按下空格一样打开列表。 */
function openOnEnter(event: KeyboardEvent<HTMLButtonElement>) {
  if (event.key !== 'Enter' || event.nativeEvent.isComposing) return;
  event.preventDefault();
  event.currentTarget.dispatchEvent(new window.KeyboardEvent('keydown', { key: ' ', bubbles: true }));
}

/** 页头与登录页共用的主题模式选择器。 */
const ThemeSwitcher: React.FC = () => {
  const { t } = useTranslation();
  const labels = useModeLabels();
  const mode = useSyncExternalStore(subscribeThemeMode, getThemeMode);
  const CurrentIcon = themeOptions.find((option) => option.mode === mode)?.Icon ?? ComputerDesktopIcon;

  return (
    <Listbox value={mode} onChange={setThemeMode}>
      <ListboxButton aria-label={t('theme.label')} onKeyDown={openOnEnter} className="header-control w-11 justify-center px-0">
        <CurrentIcon className="h-5 w-5" aria-hidden="true" />
      </ListboxButton>
      <ListboxOptions
        anchor="bottom end"
        transition
        className="z-20 w-44 origin-top-right rounded-md bg-white p-1 shadow-lg ring-1 ring-black/5 transition duration-100 ease-out [--anchor-gap:0.5rem] focus:outline-none data-[closed]:scale-95 data-[closed]:opacity-0 dark:bg-gray-800 dark:ring-gray-700"
      >
        {themeOptions.map(({ mode: optionMode, Icon }) => (
          <ListboxOption
            key={optionMode}
            value={optionMode}
            className="menu-action cursor-pointer text-gray-700 data-[focus]:bg-gray-100 data-[focus]:text-gray-900 data-[selected]:font-medium dark:text-gray-300 dark:data-[focus]:bg-gray-700 dark:data-[focus]:text-gray-100"
          >
            <Icon className="h-5 w-5 text-gray-500 dark:text-gray-300" aria-hidden="true" />
            {labels[optionMode]}
            {optionMode === mode && <CheckIcon className="ml-auto h-5 w-5" aria-hidden="true" />}
          </ListboxOption>
        ))}
      </ListboxOptions>
    </Listbox>
  );
};

export default ThemeSwitcher;
