import { useState } from "react";
import type { FormEvent } from "react";
import { useTranslation } from "react-i18next";
import type { Platform } from "../../types";
import { Modal } from "../common/Modal";
import { FormErrors } from "../common/FormErrors";
import { usePlatformsStore } from "../../stores/platforms.store";
import { useUserPlatformsStore } from "../../stores/user-platforms.store";
import { describeApiError } from "../../services/api/errors";

/** 正在编辑的平台，id 为空表示新建。 */
export type PlatformDraft = { id?: Platform["id"]; name: string };

/** 平台编辑对话框的属性。 */
interface PlatformEditorProps {
  target: PlatformDraft | null;
  onClose: () => void;
  onSaved: () => void;
  fallbackFocus?: () => HTMLElement | null;
}

/** 新建或重命名平台的对话框。 */
export function PlatformEditor({
  target,
  onClose,
  onSaved,
  fallbackFocus,
}: PlatformEditorProps) {
  const { t } = useTranslation();
  const createPlatform = usePlatformsStore((state) => state.createPlatform);
  const updatePlatform = usePlatformsStore((state) => state.updatePlatform);
  const loadUserPlatforms = useUserPlatformsStore(
    (state) => state.loadUserPlatforms,
  );
  const [shownTarget, setShownTarget] = useState(target);
  const [lastTarget, setLastTarget] = useState(target);
  const [name, setName] = useState(target?.name ?? "");
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState("");
  const [busy, setBusy] = useState(false);
  const displayTarget = target ?? lastTarget;

  if (target !== shownTarget) {
    setShownTarget(target);
    if (target) {
      setLastTarget(target);
      setName(target.name);
      setErrors({});
      setFormError("");
    }
  }

  const savePlatform = async (event: FormEvent) => {
    event.preventDefault();
    if (!target || busy) return;
    if (!name.trim()) {
      setErrors({ platformName: t("validation.required") });
      return;
    }
    setBusy(true);
    setFormError("");
    try {
      if (target.id) await updatePlatform(target.id, { name: name.trim() });
      else await createPlatform({ name: name.trim() });
      onClose();
      void loadUserPlatforms();
      onSaved();
    } catch (error) {
      const { key, params } = describeApiError(
        target.id ? "updatePlatform" : "createPlatform",
        error,
      );
      setFormError(t(key, params));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      open={!!target}
      title={t(displayTarget?.id ? "platforms.editPlatform" : "platforms.addPlatform")}
      onClose={onClose}
      busy={busy}
      fallbackFocus={fallbackFocus}
    >
      <form onSubmit={(event) => void savePlatform(event)} className="space-y-4" noValidate>
        <FormErrors
          errors={errors}
          labels={{ platformName: t("platforms.platformName") }}
        />
        {formError && (
          <p role="alert" className="error-message">
            {formError}
          </p>
        )}
        <label htmlFor="platformName" className="field-label">
          {t("platforms.platformName")}
        </label>
        <input
          id="platformName"
          className="field"
          value={name}
          onChange={(e) => setName(e.target.value)}
          aria-invalid={!!errors.platformName}
          aria-describedby={
            errors.platformName ? "platformName-error" : undefined
          }
        />
        {errors.platformName && (
          <p id="platformName-error" className="field-error">
            {errors.platformName}
          </p>
        )}
        <div className="flex justify-end gap-3">
          <button
            type="button"
            className="btn-secondary"
            disabled={busy}
            onClick={onClose}
          >
            {t("common.cancel")}
          </button>
          <button className="btn-primary" type="submit" disabled={busy}>
            {t(busy ? "common.loading" : "common.save")}
          </button>
        </div>
      </form>
    </Modal>
  );
}
