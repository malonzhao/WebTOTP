import type { Ref } from "react";
import { useTranslation } from "react-i18next";
import { useShallow } from "zustand/react/shallow";
import type { Platform } from "../../types";
import { Modal } from "../common/Modal";
import { usePlatformsStore } from "../../stores/platforms.store";

/** 平台管理对话框的属性。 */
interface PlatformManagerProps {
  open: boolean;
  onClose: () => void;
  onEdit: (platform?: Platform) => void;
  onDelete: (platform: Platform) => void;
  returnFocus?: () => HTMLElement | null;
  titleRef?: Ref<HTMLHeadingElement>;
}

/** 平台管理对话框，列出平台并提供新建、改名与删除入口。 */
export function PlatformManager({
  open,
  onClose,
  onEdit,
  onDelete,
  returnFocus,
  titleRef,
}: PlatformManagerProps) {
  const { t } = useTranslation();
  const { platforms, platformsLoading, platformLoadError, loadPlatforms } =
    usePlatformsStore(
      useShallow((state) => ({
        platforms: state.platforms,
        platformsLoading: state.isLoading,
        platformLoadError: state.loadError,
        loadPlatforms: state.loadPlatforms,
      })),
    );

  return (
    <Modal
      open={open}
      title={t("dashboard.platformManagement")}
      onClose={onClose}
      returnFocus={returnFocus}
      titleRef={titleRef}
      scrollBody={false}
    >
      <button
        className="btn-primary mb-4 shrink-0 self-start"
        onClick={() => onEdit()}
      >
        {t("platforms.addPlatform")}
      </button>
      {platformLoadError && (
        <div role="alert" className="error-message shrink-0">
          {platformLoadError}
          <button
            type="button"
            className="ml-2 min-h-11 underline"
            onClick={() => void loadPlatforms()}
          >
            {t("common.retry")}
          </button>
        </div>
      )}
      {platformsLoading && (
        <p role="status" className="shrink-0">
          {t("common.loading")}
        </p>
      )}
      <ul className="-mx-1.5 min-h-0 divide-y divide-gray-200 overflow-y-auto overscroll-contain px-1.5 dark:divide-gray-700">
        {platforms.map((platform) => (
          <li
            key={platform.id}
            className="flex flex-wrap items-center justify-between gap-2 py-3"
          >
            <span className="min-w-0 break-all font-medium">
              {platform.name}
            </span>
            <div className="flex gap-2">
              <button
                className="btn-secondary"
                onClick={() => onEdit(platform)}
                aria-label={t("common.editNamed", { name: platform.name })}
              >
                {t("common.edit")}
              </button>
              <button
                className="btn-secondary text-danger-700 dark:text-danger-300"
                onClick={() => onDelete(platform)}
                aria-label={t("common.deleteNamed", { name: platform.name })}
              >
                {t("common.delete")}
              </button>
            </div>
          </li>
        ))}
      </ul>
      {!platforms.length && !platformsLoading && (
        <p className="shrink-0">{t("platforms.noPlatformData")}</p>
      )}
    </Modal>
  );
}
