import { useCallback, useState } from "react";
import type { RefObject } from "react";
import { useTranslation } from "react-i18next";
import { useAuthStore } from "../../stores/auth.store";
import LanguageSwitcher from "../common/LanguageSwitcher";
import ThemeSwitcher from "../common/ThemeSwitcher";
import UserSettingsDropdown from "../common/UserSettingsDropdown";
import { UserSettingsForm } from "../auth/UserSettingsForm";
import { Modal } from "../common/Modal";

/** 仪表盘页头的属性。 */
interface DashboardHeaderProps {
  announce: (message: string) => void;
  onShowPlatformsManagement: () => void;
  onDialogOpen: () => void;
  settingsButtonRef: RefObject<HTMLButtonElement | null>;
}

/** 仪表盘页头，包含应用名、语言切换、主题切换、设置菜单及其打开的用户设置对话框。 */
export function DashboardHeader({
  announce,
  onShowPlatformsManagement,
  onDialogOpen,
  settingsButtonRef,
}: DashboardHeaderProps) {
  const { t } = useTranslation();
  const resetSettingsDialog = useAuthStore(
    (state) => state.resetSettingsDialog,
  );
  const [settingsOpen, setSettingsOpen] = useState(false);
  const settingsSuccess = useCallback(() => {
    setSettingsOpen(false);
    announce(t("common.success"));
  }, [announce, t]);

  return (
    <>
      <header className="border-b border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-4 py-4 sm:px-6">
          <h1 className="text-xl font-bold">{t("common.appName")}</h1>
          <div className="flex items-center gap-2">
            <LanguageSwitcher />
            <ThemeSwitcher />
            <UserSettingsDropdown
              onShowUserSettings={() => {
                onDialogOpen();
                resetSettingsDialog();
                setSettingsOpen(true);
              }}
              onShowPlatformsManagement={onShowPlatformsManagement}
              buttonRef={settingsButtonRef}
            />
          </div>
        </div>
      </header>
      <Modal
        open={settingsOpen}
        title={t("auth.userSettings")}
        onClose={() => setSettingsOpen(false)}
        returnFocus={() => settingsButtonRef.current}
      >
        <UserSettingsForm onSuccess={settingsSuccess} />
      </Modal>
    </>
  );
}
