import React, { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { CheckCircleIcon } from '@heroicons/react/20/solid';
import { FormErrors } from '../common/FormErrors';
import { VisibilityToggle } from '../common/VisibilityToggle';
import { useAuthStore } from '../../stores/auth.store';
import type { SetSecondaryPasswordDto } from '../../services/api/auth';
import {
  validateSecondaryPasswordClear,
  validateSecondaryPasswordForm,
  type SecondaryPasswordCheckMethod,
  type SecondaryPasswordField,
} from '../../utils/validation';
import { reportError } from '../../utils/report-error';

/** 二级密码分区的属性，onSuccess 在成功提示显示片刻后调用。 */
interface SecondaryPasswordSettingsProps {
  onSuccess?: () => void;
}

/** 二级密码设置表单各字段的取值。 */
type SecondaryPasswordValues = Record<SecondaryPasswordField, string>;

/** 二级密码设置表单的空白取值。 */
const EMPTY_VALUES: SecondaryPasswordValues = {
  currentPassword: '',
  currentSecondaryPassword: '',
  newSecondaryPassword: '',
  confirmSecondaryPassword: '',
};

/** 二级密码设置表单各字段对应的元素 id。 */
const FIELD_IDS: Record<SecondaryPasswordField, string> = {
  currentPassword: 'secondary-sign-in-password',
  currentSecondaryPassword: 'current-secondary-password',
  newSecondaryPassword: 'new-secondary-password',
  confirmSecondaryPassword: 'confirm-secondary-password',
};

/** 清除确认区登录密码字段的元素 id。 */
const CLEAR_FIELD_ID = 'clear-secondary-password';

/** 各校验方式对应的校验字段。 */
const CHECK_FIELDS: Record<SecondaryPasswordCheckMethod, SecondaryPasswordField> = {
  password: 'currentPassword',
  secondary: 'currentSecondaryPassword',
};

/** 设置成功后到调用 onSuccess 的毫秒数。 */
const SUCCESS_DELAY_MS = 2000;

/** 校验方式两段式控件中每一段的样式类名。 */
const segmentClassName =
  'flex min-h-11 cursor-pointer items-center gap-2 rounded-md px-3 py-2 text-sm font-medium leading-tight text-gray-700 hover:bg-white/60 has-[:checked]:bg-white has-[:checked]:text-primary-700 has-[:checked]:shadow-sm has-[:checked]:ring-1 has-[:checked]:ring-primary-600 has-[:focus-visible]:outline has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-primary-600 dark:text-gray-200 dark:hover:bg-gray-700/60 dark:has-[:checked]:bg-gray-700 dark:has-[:checked]:text-primary-200 dark:has-[:checked]:ring-primary-400 dark:has-[:focus-visible]:outline-primary-300';

/** 用户设置中的二级密码分区：状态行、设置或修改表单与清除确认区。 */
export const SecondaryPasswordSettings: React.FC<SecondaryPasswordSettingsProps> = ({ onSuccess }) => {
  const { t } = useTranslation();
  const {
    user,
    profileError,
    setSecondaryPassword,
    secondaryPasswordLoading,
    secondaryPasswordError,
    secondaryPasswordCheckError,
    secondaryPasswordSuccess,
    clearSecondaryPassword,
    clearSecondaryPasswordLoading,
    clearSecondaryPasswordError,
    clearSecondaryPasswordCheckError,
    clearSecondaryPasswordSuccess,
    resetSecondaryPasswordState,
  } = useAuthStore();

  const [checkWith, setCheckWith] = useState<SecondaryPasswordCheckMethod>('secondary');
  const [values, setValues] = useState<SecondaryPasswordValues>(EMPTY_VALUES);
  const [errors, setErrors] = useState<Partial<Record<SecondaryPasswordField, string>>>({});
  const [shown, setShown] = useState<Partial<Record<SecondaryPasswordField | 'clear', boolean>>>({});
  const [submitted, setSubmitted] = useState<{ method: SecondaryPasswordCheckMethod; wasSet: boolean } | null>(null);
  const [confirmingClear, setConfirmingClear] = useState(false);
  const [clearPassword, setClearPassword] = useState('');
  const [clearError, setClearError] = useState<string | undefined>();
  const clearFieldRef = useRef<HTMLInputElement>(null);
  const clearTriggerRef = useRef<HTMLButtonElement>(null);
  const focusAfterClearToggle = useRef<'field' | 'trigger' | null>(null);
  const successRef = useRef<HTMLDivElement>(null);

  const isSet = !!user?.hasSecondaryPassword;
  const method: SecondaryPasswordCheckMethod = isSet ? checkWith : 'password';
  const checkField = CHECK_FIELDS[method];
  const showClearConfirm = isSet && confirmingClear;
  const done = secondaryPasswordSuccess || clearSecondaryPasswordSuccess;

  const visibleErrors: Partial<Record<SecondaryPasswordField, string>> = {
    [checkField]: errors[checkField]
      || (submitted?.method === method ? secondaryPasswordCheckError : null)
      || undefined,
    newSecondaryPassword: errors.newSecondaryPassword,
    confirmSecondaryPassword: errors.confirmSecondaryPassword,
  };
  const visibleClearError = clearError || clearSecondaryPasswordCheckError || undefined;

  useEffect(() => {
    if (!done) return;
    successRef.current?.focus();
    const timer = setTimeout(() => onSuccess?.(), SUCCESS_DELAY_MS);
    return () => clearTimeout(timer);
  }, [done, onSuccess]);

  useEffect(() => {
    const target = focusAfterClearToggle.current;
    focusAfterClearToggle.current = null;
    if (target === 'field') clearFieldRef.current?.focus();
    if (target === 'trigger') clearTriggerRef.current?.focus();
  }, [showClearConfirm]);

  useEffect(() => {
    if (clearSecondaryPasswordCheckError) clearFieldRef.current?.focus();
  }, [clearSecondaryPasswordCheckError]);

  const clearServerMessages = () => {
    if (secondaryPasswordError || secondaryPasswordCheckError) resetSecondaryPasswordState();
  };

  const handleChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const name = e.target.name as SecondaryPasswordField;
    setValues(prev => ({ ...prev, [name]: e.target.value }));
    if (errors[name]) setErrors(prev => ({ ...prev, [name]: undefined }));
    clearServerMessages();
  };

  const handleCheckWithChange = (next: SecondaryPasswordCheckMethod) => {
    setCheckWith(next);
    setErrors({});
    clearServerMessages();
  };

  const toggleShown = (field: SecondaryPasswordField | 'clear') => {
    setShown(prev => ({ ...prev, [field]: !prev[field] }));
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (secondaryPasswordLoading || done) return;
    const keys = validateSecondaryPasswordForm({ method, ...values });
    const nextErrors: Partial<Record<SecondaryPasswordField, string>> = {};
    for (const [field, key] of Object.entries(keys) as [SecondaryPasswordField, string][]) {
      nextErrors[field] = t(key);
    }
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length > 0) return;

    const { newSecondaryPassword, confirmSecondaryPassword } = values;
    const dto: SetSecondaryPasswordDto = method === 'password'
      ? { currentPassword: values.currentPassword, newSecondaryPassword, confirmSecondaryPassword }
      : { currentSecondaryPassword: values.currentSecondaryPassword, newSecondaryPassword, confirmSecondaryPassword };
    setSubmitted({ method, wasSet: isSet });
    try {
      await setSecondaryPassword(dto);
      setValues(EMPTY_VALUES);
      setShown({});
      setCheckWith('secondary');
    } catch (error) {
      reportError('Secondary password save failed', error);
    }
  };

  const openClearConfirm = () => {
    focusAfterClearToggle.current = 'field';
    setConfirmingClear(true);
  };

  const cancelClearConfirm = () => {
    focusAfterClearToggle.current = 'trigger';
    setConfirmingClear(false);
    setClearPassword('');
    setClearError(undefined);
    setShown(prev => ({ ...prev, clear: false }));
    if (clearSecondaryPasswordError || clearSecondaryPasswordCheckError) resetSecondaryPasswordState();
  };

  const handleClearChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    setClearPassword(e.target.value);
    setClearError(undefined);
    if (clearSecondaryPasswordError || clearSecondaryPasswordCheckError) resetSecondaryPasswordState();
  };

  const handleClearSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (clearSecondaryPasswordLoading || done) return;
    const keys = validateSecondaryPasswordClear({ currentPassword: clearPassword });
    if (keys.currentPassword) {
      setClearError(t(keys.currentPassword));
      clearFieldRef.current?.focus();
      return;
    }
    try {
      await clearSecondaryPassword({ currentPassword: clearPassword });
      setClearPassword('');
      setConfirmingClear(false);
      setValues(EMPTY_VALUES);
      setErrors({});
      setShown({});
    } catch (error) {
      reportError('Secondary password removal failed', error);
    }
  };

  const passwordField = (
    field: SecondaryPasswordField,
    label: string,
    autoComplete: string,
    helper?: string,
  ) => {
    const id = FIELD_IDS[field];
    const error = visibleErrors[field];
    const helperId = helper ? `${id}-help` : undefined;
    const describedBy = [error ? `${id}-error` : undefined, helperId].filter(Boolean).join(' ') || undefined;
    return (
      <div>
        <label htmlFor={id} className="field-label">{label}</label>
        <div className="relative">
          <input
            type={shown[field] ? 'text' : 'password'}
            id={id}
            name={field}
            autoComplete={autoComplete}
            aria-invalid={!!error}
            aria-describedby={describedBy}
            value={values[field]}
            onChange={handleChange}
            className="field pr-12"
          />
          <VisibilityToggle
            shown={!!shown[field]}
            onToggle={() => toggleShown(field)}
            field={label}
            controls={id}
          />
        </div>
        {error && <p id={`${id}-error`} className="field-error">{error}</p>}
        {helper && <p id={helperId} className="mt-1 text-xs text-gray-600 dark:text-gray-300">{helper}</p>}
      </div>
    );
  };

  const labels: Record<SecondaryPasswordField, string> = {
    currentPassword: t('secondaryPassword.signInPassword'),
    currentSecondaryPassword: t('secondaryPassword.currentSecondaryPassword'),
    newSecondaryPassword: t('secondaryPassword.newSecondaryPassword'),
    confirmSecondaryPassword: t('secondaryPassword.confirmSecondaryPassword'),
  };
  const summaryErrors = Object.fromEntries(
    (Object.entries(visibleErrors) as [SecondaryPasswordField, string | undefined][])
      .map(([field, message]) => [FIELD_IDS[field], message]),
  );
  const summaryLabels = Object.fromEntries(
    (Object.keys(FIELD_IDS) as SecondaryPasswordField[]).map(field => [FIELD_IDS[field], labels[field]]),
  );

  if (!user) {
    return profileError
      ? <p role="alert" className="error-message mt-4">{profileError}</p>
      : <p className="mt-4 text-sm text-gray-600 dark:text-gray-300">{t('common.loading')}</p>;
  }

  const successMessage = clearSecondaryPasswordSuccess
    ? t('secondaryPassword.removeSuccess')
    : secondaryPasswordSuccess
      ? t(submitted?.wasSet ? 'secondaryPassword.changeSuccess' : 'secondaryPassword.setSuccess')
      : null;

  return (
    <div className="mt-4 space-y-4">
      <div className="p-3 bg-gray-50 dark:bg-gray-700 rounded-md">
        <p className="flex items-center gap-1.5 text-sm text-gray-600 dark:text-gray-300">
          {t('secondaryPassword.statusLabel')}
          {isSet ? (
            <span className="inline-flex items-center gap-1 font-medium text-success-700 dark:text-success-300">
              <CheckCircleIcon className="h-5 w-5 shrink-0" aria-hidden="true" />
              {t('secondaryPassword.statusSet')}
            </span>
          ) : (
            <span className="font-medium">{t('secondaryPassword.statusNotSet')}</span>
          )}
        </p>
      </div>

      {successMessage && (
        <div ref={successRef} tabIndex={-1} role="status" className="rounded-md bg-success-50 dark:bg-success-900/20 p-4">
          <p className="text-sm text-success-800 dark:text-success-200">{successMessage}</p>
        </div>
      )}

      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4" noValidate>
        <FormErrors errors={summaryErrors} labels={summaryLabels} />

        {isSet && (
          <fieldset>
            <legend className="field-label">{t('secondaryPassword.verifyWith')}</legend>
            <div className="grid grid-cols-2 gap-1 rounded-lg bg-gray-100 p-1 dark:bg-gray-900">
              <label className={segmentClassName}>
                <input
                  type="radio"
                  name="secondary-check"
                  value="secondary"
                  checked={checkWith === 'secondary'}
                  onChange={() => handleCheckWithChange('secondary')}
                  className="h-4 w-4 shrink-0 accent-primary-600 focus:outline-none dark:accent-primary-400"
                />
                {t('secondaryPassword.currentSecondaryPassword')}
              </label>
              <label className={segmentClassName}>
                <input
                  type="radio"
                  name="secondary-check"
                  value="password"
                  checked={checkWith === 'password'}
                  onChange={() => handleCheckWithChange('password')}
                  className="h-4 w-4 shrink-0 accent-primary-600 focus:outline-none dark:accent-primary-400"
                />
                {t('secondaryPassword.verifyWithSignIn')}
              </label>
            </div>
          </fieldset>
        )}

        {method === 'password'
          ? passwordField('currentPassword', labels.currentPassword, 'current-password')
          : passwordField('currentSecondaryPassword', labels.currentSecondaryPassword, 'off')}
        {passwordField('newSecondaryPassword', labels.newSecondaryPassword, 'off', t('secondaryPassword.requirements'))}
        {passwordField('confirmSecondaryPassword', labels.confirmSecondaryPassword, 'off')}

        {secondaryPasswordError && (
          <p role="alert" className="error-message">{secondaryPasswordError}</p>
        )}

        <button
          type="submit"
          disabled={secondaryPasswordLoading || done}
          className="btn-primary w-full"
        >
          {secondaryPasswordLoading
            ? t('common.loading')
            : t(isSet ? 'secondaryPassword.changeSubmit' : 'secondaryPassword.setSubmit')}
        </button>
      </form>

      {isSet && (
        <div className="space-y-3 border-t border-gray-200 pt-4 dark:border-gray-700">
          <div>
            <p className="text-sm font-medium text-gray-900 dark:text-gray-100">{t('secondaryPassword.removeTitle')}</p>
            <p className="mt-1 text-xs text-gray-600 dark:text-gray-300">{t('secondaryPassword.removeConsequence')}</p>
          </div>
          {showClearConfirm ? (
            <form onSubmit={(e) => void handleClearSubmit(e)} className="space-y-3" noValidate>
              <div>
                <label htmlFor={CLEAR_FIELD_ID} className="field-label">{labels.currentPassword}</label>
                <div className="relative">
                  <input
                    ref={clearFieldRef}
                    type={shown.clear ? 'text' : 'password'}
                    id={CLEAR_FIELD_ID}
                    name="clearCurrentPassword"
                    autoComplete="current-password"
                    aria-invalid={!!visibleClearError}
                    aria-describedby={visibleClearError ? `${CLEAR_FIELD_ID}-error` : undefined}
                    value={clearPassword}
                    onChange={handleClearChange}
                    className="field pr-12"
                  />
                  <VisibilityToggle
                    shown={!!shown.clear}
                    onToggle={() => toggleShown('clear')}
                    field={labels.currentPassword}
                    controls={CLEAR_FIELD_ID}
                  />
                </div>
                {visibleClearError && (
                  <p id={`${CLEAR_FIELD_ID}-error`} className="field-error">{visibleClearError}</p>
                )}
              </div>
              {clearSecondaryPasswordError && (
                <p role="alert" className="error-message">{clearSecondaryPasswordError}</p>
              )}
              <div className="flex justify-end gap-3">
                <button type="button" className="btn-secondary" onClick={cancelClearConfirm}>
                  {t('common.cancel')}
                </button>
                <button
                  type="submit"
                  className="btn-danger"
                  disabled={clearSecondaryPasswordLoading || done}
                >
                  {clearSecondaryPasswordLoading ? t('common.loading') : t('secondaryPassword.remove')}
                </button>
              </div>
            </form>
          ) : (
            <button
              ref={clearTriggerRef}
              type="button"
              className="btn-secondary text-danger-700 dark:text-danger-300"
              disabled={done}
              onClick={openClearConfirm}
            >
              {t('secondaryPassword.remove')}
            </button>
          )}
        </div>
      )}
    </div>
  );
};
