import { useTranslation } from "react-i18next";
import { useShallow } from "zustand/react/shallow";
import { useUserPlatformsStore } from "../../stores/user-platforms.store";

/** 列表提示的属性。 */
interface ListAlertsProps {
  refreshAll: () => Promise<void>;
  manualRefreshPending: boolean;
}

/** 账号列表加载失败与验证码获取失败的提示及其重试按钮。 */
export function ListAlerts({ refreshAll, manualRefreshPending }: ListAlertsProps) {
  const { t } = useTranslation();
  const { isLoading, listError, codesError, loadUserPlatforms } =
    useUserPlatformsStore(
      useShallow((state) => ({
        isLoading: state.isLoading,
        listError: state.listError,
        codesError: state.codesError,
        loadUserPlatforms: state.loadUserPlatforms,
      })),
    );

  return (
    <>
      {listError && (
        <div className="error-message mb-4" role="alert">
          {listError}
          <button
            type="button"
            className="ml-3 min-h-11 underline"
            disabled={isLoading}
            onClick={() => void loadUserPlatforms()}
          >
            {t("common.retry")}
          </button>
        </div>
      )}
      {codesError && (
        <div className="error-message mb-4" role="alert">
          {codesError}
          <button
            type="button"
            className="ml-3 min-h-11 underline"
            disabled={manualRefreshPending}
            onClick={() => void refreshAll()}
          >
            {t("common.retry")}
          </button>
        </div>
      )}
    </>
  );
}
