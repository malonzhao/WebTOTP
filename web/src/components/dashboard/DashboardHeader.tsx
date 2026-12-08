import type { RefObject } from "react";
import { useTranslation } from "react-i18next";
import LanguageSwitcher from "../common/LanguageSwitcher";
import ThemeSwitcher from "../common/ThemeSwitcher";
import UserSettingsDropdown from "../common/UserSettingsDropdown";

/** 仪表盘页头的属性。 */
interface DashboardHeaderProps {
  onShowUserSettings: () => void;
  onShowPlatformsManagement: () => void;
  settingsButtonRef: RefObject<HTMLButtonElement | null>;
}

/** 仪表盘页头，包含应用名、语言切换、主题切换与设置菜单，菜单选择交给上层处理。 */
export function DashboardHeader({
  onShowUserSettings,
  onShowPlatformsManagement,
  settingsButtonRef,
}: DashboardHeaderProps) {
  const { t } = useTranslation();

  return (
    <header className="border-b border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
      <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-4 py-4 sm:px-6">
        <h1 className="text-xl font-bold">{t("common.appName")}</h1>
        <div className="flex items-center gap-2">
          <LanguageSwitcher />
          <ThemeSwitcher />
          <UserSettingsDropdown
            onShowUserSettings={onShowUserSettings}
            onShowPlatformsManagement={onShowPlatformsManagement}
            buttonRef={settingsButtonRef}
          />
        </div>
      </div>
    </header>
  );
}
