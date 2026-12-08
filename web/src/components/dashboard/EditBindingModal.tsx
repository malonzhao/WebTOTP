import { useLayoutEffect, useRef, useState } from "react";
import type { FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { useShallow } from "zustand/react/shallow";
import type { UserPlatformWithPlatform } from "../../types";
import { Modal } from "../common/Modal";
import { FormErrors } from "../common/FormErrors";
import { usePlatformsStore } from "../../stores/platforms.store";
import { useUserPlatformsStore } from "../../stores/user-platforms.store";
import { usePrivacyStore } from "../../stores/privacy.store";
import { describeApiError } from "../../services/api/errors";
import type { UpdateUserPlatformDto } from "../../services/api/user-platforms";
import { validateBindingEdit } from "../../utils/binding-form";
import type { BindingEditDraft } from "../../utils/binding-form";

/** 编辑绑定对话框的属性。 */
interface EditBindingModalProps {
  item: UserPlatformWithPlatform | null;
  onClose: () => void;
  onSaved: () => void;
  onSavingChange: (saving: boolean) => void;
  onSaveError: (message: string) => void;
  returnFocus?: () => HTMLElement | null;
  fallbackFocus?: () => HTMLElement | null;
}

/** 编辑已显示卡片绑定的对话框，可修改所属平台与账户名，账户名取自该卡片的明文。 */
export function EditBindingModal({
  item,
  onClose,
  onSaved,
  onSavingChange,
  onSaveError,
  returnFocus,
  fallbackFocus,
}: EditBindingModalProps) {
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
  const updateUserPlatform = useUserPlatformsStore(
    (state) => state.updateUserPlatform,
  );
  const settleDeletion = useUserPlatformsStore(
    (state) => state.settleDeletion,
  );
  const plainAccount = usePrivacyStore((state) =>
    item ? state.plain.get(item.id)?.accountName : undefined,
  );
  const [shownItem, setShownItem] = useState(item);
  const [editedId, setEditedId] = useState(item?.id ?? null);
  const editedMasked = usePrivacyStore(
    (state) => editedId !== null && !state.revealed.has(editedId),
  );
  const [originalAccount, setOriginalAccount] = useState(plainAccount ?? "");
  const [draft, setDraft] = useState<BindingEditDraft>({
    platformId: item?.platformId ?? "",
    accountName: plainAccount ?? "",
  });
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState("");
  const [notFound, setNotFound] = useState(false);
  const [busy, setBusy] = useState(false);
  const latestItem = useRef(item);

  useLayoutEffect(() => {
    latestItem.current = item;
  });

  if (item !== shownItem) {
    setShownItem(item);
    if (item) {
      setEditedId(item.id);
      setOriginalAccount(plainAccount ?? "");
      setDraft({ platformId: item.platformId, accountName: plainAccount ?? "" });
      setErrors({});
      setFormError("");
      setNotFound(false);
    }
  }

  const changeDraft = (field: keyof BindingEditDraft, value: string) => {
    setDraft((current) => ({ ...current, [field]: value }));
    setErrors((current) => {
      if (!current[field]) return current;
      const next = { ...current };
      delete next[field];
      return next;
    });
  };
  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || notFound || !item) return;
    const nextErrors: Record<string, string> = {};
    for (const [field, key] of Object.entries(validateBindingEdit(draft)))
      if (key) nextErrors[field] = t(key);
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length) return;
    const accountName = draft.accountName.trim();
    const patch: UpdateUserPlatformDto = {};
    if (draft.platformId !== item.platformId) patch.platformId = draft.platformId;
    if (accountName !== originalAccount) patch.accountName = accountName;
    if (!Object.keys(patch).length) {
      onClose();
      return;
    }
    setBusy(true);
    onSavingChange(true);
    setFormError("");
    try {
      await settleDeletion();
      await updateUserPlatform(item.id, patch);
      if (patch.accountName !== undefined)
        usePrivacyStore
          .getState()
          .updatePlain(item.id, { accountName: patch.accountName });
      onClose();
      onSaved();
    } catch (error) {
      const { key, params } = describeApiError("updateBinding", error);
      if (latestItem.current === null) {
        onSaveError(t(key, params));
        return;
      }
      if (key === "errors.bindingNotFound") setNotFound(true);
      setFormError(t(key, params));
    } finally {
      setBusy(false);
      onSavingChange(false);
    }
  };

  return (
    <Modal
      open={!!item}
      title={t("dashboard.editBinding")}
      onClose={onClose}
      busy={busy}
      returnFocus={returnFocus}
      fallbackFocus={fallbackFocus}
    >
      <form onSubmit={(event) => void save(event)} className="space-y-4" noValidate>
        <FormErrors
          errors={errors}
          labels={{
            platformId: t("dashboard.platform"),
            accountName: t("dashboard.accountName"),
          }}
        />
        {formError && (
          <p role="alert" className="error-message">
            {formError}
          </p>
        )}
        {platformLoadError && (
          <div className="error-message" role="alert">
            {platformLoadError}
            <button
              type="button"
              className="ml-2 min-h-11 underline"
              disabled={busy || platformsLoading}
              onClick={() => void loadPlatforms()}
            >
              {t("common.retry")}
            </button>
          </div>
        )}
        <div>
          <label htmlFor="platformId" className="field-label">
            {t("dashboard.selectPlatform")}
          </label>
          <select
            id="platformId"
            className="field"
            value={draft.platformId}
            onChange={(e) => changeDraft("platformId", e.target.value)}
            aria-invalid={!!errors.platformId}
            aria-describedby={errors.platformId ? "platformId-error" : undefined}
          >
            <option value="">{t("dashboard.selectPlatform")}</option>
            {shownItem?.platform &&
              !platforms.some((platform) => platform.id === shownItem.platformId) && (
                <option value={shownItem.platform.id}>
                  {shownItem.platform.name}
                </option>
              )}
            {platforms.map((platform) => (
              <option value={platform.id} key={platform.id}>
                {platform.name}
              </option>
            ))}
          </select>
          {errors.platformId && (
            <p id="platformId-error" className="field-error">
              {errors.platformId}
            </p>
          )}
        </div>
        <div>
          <label htmlFor="accountName" className="field-label">
            {t("dashboard.accountName")}
          </label>
          <input
            id="accountName"
            className="field"
            value={editedMasked ? "" : draft.accountName}
            onChange={(e) => changeDraft("accountName", e.target.value)}
            placeholder="name@example.com"
            aria-invalid={!!errors.accountName}
            aria-describedby={
              errors.accountName ? "accountName-error" : undefined
            }
          />
          {errors.accountName && (
            <p id="accountName-error" className="field-error">
              {errors.accountName}
            </p>
          )}
        </div>
        <div className="flex justify-end gap-3 pt-2">
          <button
            type="button"
            className="btn-secondary"
            onClick={onClose}
            disabled={busy}
          >
            {t("common.cancel")}
          </button>
          <button
            type="submit"
            className="btn-primary"
            disabled={busy || notFound}
          >
            {t(busy ? "common.loading" : "common.save")}
          </button>
        </div>
      </form>
    </Modal>
  );
}
