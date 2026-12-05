import { useTranslation } from "react-i18next";
import { useShallow } from "zustand/react/shallow";
import { useUserPlatformsStore } from "../../stores/user-platforms.store";

/** 账号列表底部的加载更多按钮及其失败提示。 */
export function LoadMoreSection() {
  const { t } = useTranslation();
  const {
    isLoading,
    isLoadingMore,
    hasMore,
    loadMoreError,
    loadMoreUserPlatforms,
    dismissLoadMoreError,
  } = useUserPlatformsStore(
    useShallow((state) => ({
      isLoading: state.isLoading,
      isLoadingMore: state.isLoadingMore,
      hasMore: state.hasMore,
      loadMoreError: state.loadMoreError,
      loadMoreUserPlatforms: state.loadMoreUserPlatforms,
      dismissLoadMoreError: state.dismissLoadMoreError,
    })),
  );

  return (
    <>
      {loadMoreError && (
        <div className="error-message mt-6" role="alert">
          {loadMoreError}
          <button
            type="button"
            className="ml-3 min-h-11 underline"
            disabled={isLoading || isLoadingMore}
            onClick={() => void loadMoreUserPlatforms()}
          >
            {t("common.retry")}
          </button>
          <button
            type="button"
            className="ml-3 min-h-11 underline"
            onClick={dismissLoadMoreError}
          >
            {t("common.dismiss")}
          </button>
        </div>
      )}
      {hasMore && (
        <div className="mt-6 text-center">
          <button
            className="btn-secondary"
            disabled={isLoading || isLoadingMore}
            onClick={() => void loadMoreUserPlatforms()}
          >
            {t(isLoadingMore ? "common.loading" : "dashboard.loadMore")}
          </button>
        </div>
      )}
    </>
  );
}
