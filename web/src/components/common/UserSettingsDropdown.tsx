import React from 'react';
import type { Ref } from 'react';
import { useTranslation } from 'react-i18next';
import { Menu, MenuButton, MenuItem, MenuItems } from '@headlessui/react';
import { ChevronDownIcon, ArrowRightOnRectangleIcon, KeyIcon, Cog6ToothIcon } from '@heroicons/react/24/outline';
import { useAuthStore } from '../../stores/auth.store';

interface UserSettingsDropdownProps {
  onShowUserSettings: () => void;
  onShowPlatformsManagement: () => void;
  buttonRef?: Ref<HTMLButtonElement>;
}

const menuActionClass =
  'menu-action text-gray-700 data-[focus]:bg-gray-100 data-[focus]:text-gray-900 dark:text-gray-300 dark:data-[focus]:bg-gray-700 dark:data-[focus]:text-gray-100';

/** 页头的用户设置下拉菜单，提供平台管理、用户设置与退出登录入口。 */
const UserSettingsDropdown: React.FC<UserSettingsDropdownProps> = ({ onShowUserSettings, onShowPlatformsManagement, buttonRef }) => {
  const { t } = useTranslation();
  const { logout } = useAuthStore();

  const handleLogout = async () => {
    await logout();
  };

  return (
    <Menu>
      <MenuButton ref={buttonRef} className="header-control w-28 justify-center">
        {t('common.settings')}
        <ChevronDownIcon className="-mr-1 h-5 w-5" aria-hidden="true" />
      </MenuButton>
      <MenuItems
        anchor="bottom end"
        transition
        className="z-20 w-56 origin-top-right rounded-md bg-white p-1 shadow-lg ring-1 ring-black/5 transition duration-100 ease-out [--anchor-gap:0.5rem] focus:outline-none data-[closed]:scale-95 data-[closed]:opacity-0 dark:bg-gray-800 dark:ring-gray-700"
      >
        <MenuItem>
          <button type="button" onClick={onShowPlatformsManagement} className={menuActionClass}>
            <Cog6ToothIcon className="h-5 w-5 text-gray-500 dark:text-gray-300" aria-hidden="true" />
            {t('dashboard.platformManagement')}
          </button>
        </MenuItem>
        <MenuItem>
          <button type="button" onClick={onShowUserSettings} className={menuActionClass}>
            <KeyIcon className="h-5 w-5 text-gray-500 dark:text-gray-300" aria-hidden="true" />
            {t('auth.userSettings')}
          </button>
        </MenuItem>
        <div role="separator" className="my-1 border-t border-gray-200 dark:border-gray-600" />
        <MenuItem>
          <button type="button" onClick={() => void handleLogout()} className={menuActionClass}>
            <ArrowRightOnRectangleIcon className="h-5 w-5 text-gray-500 dark:text-gray-300" aria-hidden="true" />
            {t('auth.logout')}
          </button>
        </MenuItem>
      </MenuItems>
    </Menu>
  );
};

export default UserSettingsDropdown;
