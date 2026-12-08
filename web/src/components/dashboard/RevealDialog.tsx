import { useEffect, useRef, useState } from "react";
import type { FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Modal } from "../common/Modal";
import { VisibilityToggle } from "../common/VisibilityToggle";
import { UnmountSignal } from "../common/UnmountSignal";
import { useAuthStore } from "../../stores/auth.store";
import { waitParams } from "../../services/api/errors";
import { secondsLeft } from "../../utils/privacy";

/** 验证对话框关闭的原因：取消、验证通过，或服务端报告尚未设置二级密码。 */
export type RevealOutcome = "cancelled" | "verified" | "notSet";

/** 二级密码验证对话框的属性。 */
interface RevealDialogProps {
  open: boolean;
  onClose: (outcome: RevealOutcome) => void;
  onClosed: () => void;
  returnFocus: () => HTMLElement | null;
}

/** 限流倒计时的刷新间隔（毫秒）。 */
const COUNTDOWN_TICK_MS = 250;

/** 输入二级密码并交服务端验证的对话框。 */
export function RevealDialog({
  open,
  onClose,
  onClosed,
  returnFocus,
}: RevealDialogProps) {
  const { t } = useTranslation();
  const verifySecondaryPassword = useAuthStore(
    (state) => state.verifySecondaryPassword,
  );
  const [shownOpen, setShownOpen] = useState(open);
  const [password, setPassword] = useState("");
  const [passwordShown, setPasswordShown] = useState(false);
  const [fieldError, setFieldError] = useState("");
  const [formError, setFormError] = useState("");
  const [retryAt, setRetryAt] = useState<number | null>(null);
  const [now, setNow] = useState(0);
  const [busy, setBusy] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);
  const waitSeconds = retryAt === null ? 0 : secondsLeft(retryAt, now);
  const waiting = waitSeconds > 0;

  if (open !== shownOpen) {
    setShownOpen(open);
    if (open) {
      setPassword("");
      setPasswordShown(false);
      setFieldError("");
      setFormError("");
      setRetryAt(null);
    }
  }

  useEffect(() => {
    if (retryAt === null) return;
    const timer = setInterval(() => {
      const current = Date.now();
      setNow(current);
      if (current >= retryAt) setRetryAt(null);
    }, COUNTDOWN_TICK_MS);
    return () => clearInterval(timer);
  }, [retryAt]);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || waiting) return;
    if (!password) {
      setFieldError("validation.required");
      inputRef.current?.focus();
      return;
    }
    setBusy(true);
    setFieldError("");
    setFormError("");
    const result = await verifySecondaryPassword(password);
    setBusy(false);
    if (result.status === "verified") {
      onClose("verified");
      return;
    }
    if (result.status === "notSet") {
      onClose("notSet");
      return;
    }
    if (result.status === "wrongPassword") {
      setPassword("");
      setFieldError("errors.secondaryPasswordIncorrect");
    } else if (result.status === "throttled" && result.retryAfterSeconds) {
      const current = Date.now();
      setNow(current);
      setRetryAt(current + result.retryAfterSeconds * 1000);
    } else {
      setFormError(result.message);
    }
    inputRef.current?.focus();
  };

  const message = waiting
    ? t("errors.secondaryPasswordThrottled", waitParams(waitSeconds))
    : formError;

  return (
    <Modal
      open={open}
      title={t("privacy.verifyTitle")}
      onClose={() => onClose("cancelled")}
      busy={busy}
      initialFocus={inputRef}
      returnFocus={returnFocus}
    >
      <UnmountSignal onUnmount={onClosed} />
      <form
        onSubmit={(event) => void submit(event)}
        className="space-y-4"
        noValidate
      >
        <p className="text-sm text-gray-600 dark:text-gray-300">
          {t("privacy.verifyHint")}
        </p>
        <div>
          <label htmlFor="revealSecondaryPassword" className="field-label">
            {t("privacy.secondaryPassword")}
          </label>
          <div className="relative">
            <input
              ref={inputRef}
              type={passwordShown ? "text" : "password"}
              id="revealSecondaryPassword"
              name="secondaryPassword"
              autoComplete="off"
              aria-invalid={!!fieldError}
              aria-describedby={
                fieldError ? "revealSecondaryPassword-error" : undefined
              }
              value={password}
              onChange={(event) => {
                setPassword(event.target.value);
                setFieldError("");
              }}
              className="field pr-12"
            />
            <VisibilityToggle
              shown={passwordShown}
              onToggle={() => setPasswordShown((current) => !current)}
              field={t("privacy.secondaryPassword")}
              controls="revealSecondaryPassword"
            />
          </div>
          {fieldError && (
            <p id="revealSecondaryPassword-error" className="field-error">
              {t(fieldError)}
            </p>
          )}
        </div>
        {message && (
          <p role="alert" className="error-message">
            {message}
          </p>
        )}
        <div className="flex justify-end gap-3 pt-2">
          <button
            type="button"
            className="btn-secondary"
            onClick={() => onClose("cancelled")}
            disabled={busy}
          >
            {t("common.cancel")}
          </button>
          <button
            type="submit"
            className="btn-primary"
            disabled={busy || waiting}
          >
            {t(busy ? "common.loading" : "privacy.verify")}
          </button>
        </div>
      </form>
    </Modal>
  );
}
