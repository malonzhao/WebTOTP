import { useRef, useState } from "react";
import type { FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { useShallow } from "zustand/react/shallow";
import { Modal } from "../common/Modal";
import { FormErrors } from "../common/FormErrors";
import { VisibilityToggle } from "../common/VisibilityToggle";
import { usePlatformsStore } from "../../stores/platforms.store";
import { useUserPlatformsStore } from "../../stores/user-platforms.store";
import { describeApiError } from "../../services/api/errors";
import { checkSecret } from "../../utils/secret";
import { parseOtpauth } from "../../utils/otpauth";
import {
  emptyBinding,
  secretErrorKey,
  validateBinding,
} from "../../utils/binding-form";
import type { BindingDraft } from "../../utils/binding-form";

/** 从设置链接导入时可被填入的字段。 */
type ImportedField = "secret" | "accountName" | "platform";

/** 添加账号对话框的属性。 */
interface BindAccountModalProps {
  open: boolean;
  onClose: () => void;
  onAdded: () => void;
}

/** 添加账号对话框，包含平台选择、内联新建平台与密钥校验。 */
export function BindAccountModal({
  open,
  onClose,
  onAdded,
}: BindAccountModalProps) {
  const { t } = useTranslation();
  const { platforms, platformsLoading, platformLoadError, loadPlatforms, createPlatform } =
    usePlatformsStore(
      useShallow((state) => ({
        platforms: state.platforms,
        platformsLoading: state.isLoading,
        platformLoadError: state.loadError,
        loadPlatforms: state.loadPlatforms,
        createPlatform: state.createPlatform,
      })),
    );
  const createUserPlatform = useUserPlatformsStore(
    (state) => state.createUserPlatform,
  );
  const settleDeletion = useUserPlatformsStore(
    (state) => state.settleDeletion,
  );
  const [wasOpen, setWasOpen] = useState(open);
  const [binding, setBinding] = useState(emptyBinding);
  const platformSelectRef = useRef<HTMLSelectElement>(null);
  const [showSecret, setShowSecret] = useState(false);
  const [secretBlurred, setSecretBlurred] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState("");
  const [busy, setBusy] = useState(false);
  const [inlinePlatformName, setInlinePlatformName] = useState("");
  const [showInlinePlatform, setShowInlinePlatform] = useState(false);
  const [inlineError, setInlineError] = useState("");
  const [importedFields, setImportedFields] = useState<ImportedField[]>([]);

  if (open !== wasOpen) {
    setWasOpen(open);
    if (open) {
      setErrors({});
      setFormError("");
    }
  }

  const closeBinding = () => {
    onClose();
    setBinding(emptyBinding);
    setShowSecret(false);
    setSecretBlurred(false);
    setShowInlinePlatform(false);
    setInlinePlatformName("");
    setImportedFields([]);
  };
  const clearErrors = (fields: (keyof BindingDraft)[]) => {
    setErrors((current) => {
      if (!fields.some((field) => current[field])) return current;
      const next = { ...current };
      for (const field of fields) delete next[field];
      return next;
    });
  };
  const changeBinding = (field: keyof BindingDraft, value: string) => {
    setBinding((current) => ({ ...current, [field]: value }));
    clearErrors([field]);
    setImportedFields([]);
  };
  const changeSecret = (value: string) => {
    setSecretBlurred(false);
    const link = parseOtpauth(value);
    if (link.kind !== "ok") {
      changeBinding("secret", value);
      return;
    }
    const next = { ...binding, secret: link.secret };
    const filled: ImportedField[] = ["secret"];
    if (!binding.accountName.trim() && link.account) {
      next.accountName = link.account;
      filled.push("accountName");
    }
    if (!binding.platformId && link.issuer) {
      const issuer = link.issuer.toLowerCase();
      const match = platforms.find(
        (platform) => platform.name.trim().toLowerCase() === issuer,
      );
      if (match) {
        next.platformId = match.id;
        filled.push("platform");
      } else {
        setInlinePlatformName(link.issuer);
        setShowInlinePlatform(true);
        setInlineError("");
      }
    }
    setBinding(next);
    const fields: (keyof BindingDraft)[] = ["secret", "accountName", "platformId"];
    clearErrors(fields.filter((field) => next[field] !== binding[field]));
    setImportedFields(filled);
  };
  const importedLabels: Record<ImportedField, string> = {
    secret: t("dashboard.importedFields.secret"),
    accountName: t("dashboard.importedFields.accountName"),
    platform: t("dashboard.importedFields.platform"),
  };
  const importNote = importedFields.length
    ? t("dashboard.importedFromLink", {
        fields: importedFields.map((field) => importedLabels[field]),
      })
    : "";
  const secretKey = secretErrorKey(binding.secret, false, secretBlurred);
  const secretError = errors.secret || (secretKey ? t(secretKey) : "");
  const bind = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    const nextErrors: Record<string, string> = {};
    for (const [field, key] of Object.entries(validateBinding(binding)))
      if (key) nextErrors[field] = t(key);
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length) return;
    setBusy(true);
    setFormError("");
    try {
      await settleDeletion();
      await createUserPlatform({
        ...binding,
        accountName: binding.accountName.trim(),
        secret: checkSecret(binding.secret).secret,
      });
      closeBinding();
      onAdded();
    } catch (error) {
      const { key, params } = describeApiError("createBinding", error);
      setFormError(t(key, params));
    } finally {
      setBusy(false);
    }
  };
  const createInlinePlatform = async () => {
    if (busy) return;
    if (!inlinePlatformName.trim()) {
      setInlineError(t("validation.required"));
      return;
    }
    setBusy(true);
    setInlineError("");
    try {
      const platform = await createPlatform({
        name: inlinePlatformName.trim(),
      });
      changeBinding("platformId", platform.id);
      platformSelectRef.current?.focus();
      setShowInlinePlatform(false);
      setInlinePlatformName("");
    } catch (error) {
      const { key, params } = describeApiError("createPlatform", error);
      setInlineError(t(key, params));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      open={open}
      title={t("dashboard.bindPlatform")}
      onClose={closeBinding}
      busy={busy}
    >
      <form onSubmit={(event) => void bind(event)} className="space-y-4" noValidate>
        <FormErrors
          errors={errors}
          labels={{
            platformId: t("dashboard.platform"),
            accountName: t("dashboard.accountName"),
            secret: t("dashboard.otpSecret"),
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
            ref={platformSelectRef}
            className="field"
            value={binding.platformId}
            onChange={(e) => changeBinding("platformId", e.target.value)}
            aria-invalid={!!errors.platformId}
            aria-describedby={errors.platformId ? "platformId-error" : undefined}
          >
            <option value="">{t("dashboard.selectPlatform")}</option>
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
          <button
            type="button"
            className="mt-2 min-h-11 text-sm font-medium text-primary-700 underline dark:text-primary-300"
            onClick={() => {
              setShowInlinePlatform(!showInlinePlatform);
              setInlineError("");
            }}
            aria-expanded={showInlinePlatform}
          >
            {t("platforms.addPlatform")}
          </button>
          {showInlinePlatform && (
            <div className="mt-2 rounded-lg border border-gray-200 p-3 dark:border-gray-600">
              <label htmlFor="inline-platform" className="field-label">
                {t("platforms.platformName")}
              </label>
              <input
                id="inline-platform"
                className="field"
                value={inlinePlatformName}
                onChange={(e) => {
                  setInlinePlatformName(e.target.value);
                  setImportedFields([]);
                }}
                aria-invalid={!!inlineError}
                aria-describedby={
                  inlineError ? "inline-platform-error" : undefined
                }
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    void createInlinePlatform();
                  }
                }}
              />
              {inlineError && (
                <p
                  id="inline-platform-error"
                  role="alert"
                  className="field-error"
                >
                  {inlineError}
                </p>
              )}
              <button
                type="button"
                className="btn-secondary mt-2"
                disabled={busy}
                onClick={() => void createInlinePlatform()}
              >
                {t(busy ? "common.loading" : "common.add")}
              </button>
            </div>
          )}
        </div>
        <div>
          <label htmlFor="accountName" className="field-label">
            {t("dashboard.accountName")}
          </label>
          <input
            id="accountName"
            className="field"
            value={binding.accountName}
            onChange={(e) => changeBinding("accountName", e.target.value)}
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
        <div>
          <label htmlFor="secret" className="field-label">
            {t("dashboard.otpSecret")}
          </label>
          <div className="relative">
            <input
              id="secret"
              name="totp-secret"
              className={`field pr-12 ${showSecret ? "font-mono" : "[-webkit-text-security:disc]"}`}
              type="text"
              autoComplete="off"
              spellCheck={false}
              autoCapitalize="off"
              autoCorrect="off"
              data-1p-ignore
              data-lpignore="true"
              data-form-type="other"
              value={binding.secret}
              onChange={(e) => changeSecret(e.target.value)}
              onBlur={() => setSecretBlurred(true)}
              aria-invalid={!!secretError}
              aria-describedby={`secret-hint${secretError ? " secret-error" : ""}`}
            />
            <VisibilityToggle
              shown={showSecret}
              onToggle={() => setShowSecret(!showSecret)}
              field={t("dashboard.otpSecret")}
              controls="secret"
              keepFieldFocus
            />
          </div>
          <p
            id="secret-hint"
            className="mt-2 text-sm text-gray-600 dark:text-gray-300"
          >
            {t("dashboard.secretHint")}
          </p>
          {secretError && (
            <p id="secret-error" className="field-error">
              {secretError}
            </p>
          )}
          {importNote && (
            <p id="secret-import-note" className="info-message mt-2">
              {importNote}
            </p>
          )}
        </div>
        <div className="flex justify-end gap-3 pt-2">
          <button
            type="button"
            className="btn-secondary"
            onClick={closeBinding}
            disabled={busy}
          >
            {t("common.cancel")}
          </button>
          <button type="submit" className="btn-primary" disabled={busy}>
            {t(busy ? "common.loading" : "dashboard.bindPlatform")}
          </button>
        </div>
      </form>
    </Modal>
  );
}
