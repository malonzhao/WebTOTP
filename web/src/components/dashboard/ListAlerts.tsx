import { useTranslation } from "react-i18next";
import { useShallow } from "zustand/react/shallow";
import { useUserPlatformsStore } from "../../stores/user-platforms.store";

/** 列表提示的属性。 */
interface ListAlertsProps {
  refreshAll: () => Promise<void>;
  manualRefreshPending: boolean;
}

/** 账号列表加载失败、验证码获取失败与延迟删除失败的提示及其操作按钮。 */
export function ListAlerts({ refreshAll, manualRefreshPending }: ListAlertsProps) {
  const { t } = useTranslation();
  const {
    isLoading,
    listError,
    codesError,
    deleteError,
    loadUserPlatforms,
    retryDeletion,
    dismissDeleteError,
  } = useUserPlatformsStore(
    useShallow((state) => ({
      isLoading: state.isLoading,
      listError: state.listError,
      codesError: state.codesError,
      deleteError: state.deleteError,
      loadUserPlatforms: state.loadUserPlatforms,
      retryDeletion: state.retryDeletion,
      dismissDeleteError: state.dismissDeleteError,
    })),
  );

  return (
    <>
      {deleteError && (
        <div className="error-message mb-4" role="alert">
          {deleteError.message}
          <button
            type="button"
            className="ml-3 min-h-11 underline"
            onClick={() => void retryDeletion()}
          >
            {t("common.retry")}
          </button>
          <button
            type="button"
            className="ml-3 min-h-11 underline"
            onClick={dismissDeleteError}
          >
            {t("common.dismiss")}
          </button>
        </div>
      )}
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
