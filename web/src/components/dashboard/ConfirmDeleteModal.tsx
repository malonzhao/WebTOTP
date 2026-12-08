import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { Platform, UserPlatformWithPlatform } from "../../types";
import { Modal } from "../common/Modal";
import { useUserPlatformsStore } from "../../stores/user-platforms.store";
import { usePlatformsStore } from "../../stores/platforms.store";
import { usePrivacyStore } from "../../stores/privacy.store";
import { displayAccount } from "../../utils/privacy";
import { describeApiError } from "../../services/api/errors";

/** 待确认删除的对象，可以是一个绑定或一个平台。 */
export type DeleteTarget =
  | { kind: "binding"; item: UserPlatformWithPlatform }
  | { kind: "platform"; platform: Platform };

/** 删除确认对话框的属性。 */
interface ConfirmDeleteModalProps {
  target: DeleteTarget | null;
  onClose: () => void;
  onDeleted: (target: DeleteTarget) => void;
  returnFocus?: () => HTMLElement | null;
  fallbackFocus?: () => HTMLElement | null;
}

/** 绑定与平台共用的删除确认对话框。 */
export function ConfirmDeleteModal({
  target,
  onClose,
  onDeleted,
  returnFocus,
  fallbackFocus,
}: ConfirmDeleteModalProps) {
  const { t } = useTranslation();
  const scheduleDeletion = useUserPlatformsStore(
    (state) => state.scheduleDeletion,
  );
  const settleDeletion = useUserPlatformsStore(
    (state) => state.settleDeletion,
  );
  const loadUserPlatforms = useUserPlatformsStore(
    (state) => state.loadUserPlatforms,
  );
  const deletePlatform = usePlatformsStore((state) => state.deletePlatform);
  const [shownTarget, setShownTarget] = useState(target);
  const [lastTarget, setLastTarget] = useState(target);
  const [formError, setFormError] = useState("");
  const [busy, setBusy] = useState(false);
  const cancelRef = useRef<HTMLButtonElement>(null);
  const displayTarget = target ?? lastTarget;
  const binding = displayTarget?.kind === "binding";
  const revealed = usePrivacyStore(
    (state) =>
      displayTarget?.kind === "binding" &&
      state.revealed.has(displayTarget.item.id),
  );
  const accountName = usePrivacyStore((state) =>
    displayTarget?.kind === "binding"
      ? state.plain.get(displayTarget.item.id)?.accountName
      : undefined,
  );

  if (target !== shownTarget) {
    setShownTarget(target);
    if (target) {
      setLastTarget(target);
      setFormError("");
    }
  }

  const confirmDelete = async () => {
    if (busy || !target) return;
    if (target.kind === "binding") {
      scheduleDeletion(target.item);
      onClose();
      onDeleted(target);
      return;
    }
    setBusy(true);
    setFormError("");
    try {
      await settleDeletion();
      await deletePlatform(target.platform.id);
      onClose();
      await loadUserPlatforms();
      onDeleted(target);
    } catch (error) {
      const { key, params } = describeApiError("deletePlatform", error);
      setFormError(t(key, params));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      open={!!target}
      title={t(binding ? "dashboard.deleteBinding" : "platforms.deletePlatform")}
      onClose={onClose}
      busy={busy}
      initialFocus={cancelRef}
      returnFocus={returnFocus}
      fallbackFocus={fallbackFocus}
    >
      <p className="mb-3 break-words font-medium">
        {displayTarget?.kind === "binding"
          ? `${displayTarget.item.platform?.name || ""} · ${displayAccount(accountName, revealed)}`
          : displayTarget?.platform.name}
      </p>
      <p className="text-sm text-gray-600 dark:text-gray-300">
        {t(binding ? "dashboard.deleteWarning" : "platforms.deletePlatformConfirm")}
      </p>
      {formError && (
        <p role="alert" className="error-message mt-3">
          {formError}
        </p>
      )}
      <div className="mt-6 flex justify-end gap-3">
        <button
          ref={cancelRef}
          className="btn-secondary"
          disabled={busy}
          onClick={onClose}
        >
          {t("common.cancel")}
        </button>
        <button
          className="btn-danger aria-disabled:cursor-not-allowed aria-disabled:opacity-50"
          aria-disabled={busy}
          onClick={() => void confirmDelete()}
        >
          {t(busy ? "common.loading" : "common.delete")}
        </button>
      </div>
    </Modal>
  );
}
