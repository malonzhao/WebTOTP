import { FormErrors } from '../common/FormErrors';
import React, { useState, useEffect, useMemo, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { Tab, TabGroup, TabList, TabPanel, TabPanels } from '@headlessui/react';
import { EyeIcon, EyeSlashIcon } from '@heroicons/react/24/outline';
import { useAuthStore } from '../../stores/auth.store';
import type { UpdatePasswordDto, UpdateUsernameDto } from '../../services/api/auth';
import { validatePasswordChange } from '../../utils/validation';
import { reportError } from '../../utils/report-error';

interface UserSettingsFormProps {
  onSuccess?: () => void;
}

/** 设置分区标签按选中状态返回的样式类名。 */
const tabClassName = ({ selected }: { selected: boolean }) =>
  `-mb-px min-h-11 whitespace-nowrap border-b-2 px-1 text-sm font-medium ${
    selected
      ? 'border-blue-700 text-blue-700 dark:border-blue-300 dark:text-blue-300'
      : 'border-transparent text-gray-600 hover:border-gray-300 hover:text-gray-800 dark:text-gray-300 dark:hover:border-gray-500 dark:hover:text-gray-100'
  }`;

/** 密码可见性切换按钮的样式类名。 */
const visibilityToggleClassName =
  'absolute inset-y-0 right-0 flex min-w-11 items-center justify-center rounded-r-lg text-gray-700 hover:text-gray-900 dark:text-gray-200 dark:hover:text-white';

/** 按密码当前是否可见显示睁眼或闭眼图标。 */
const VisibilityIcon: React.FC<{ visible: boolean }> = ({ visible }) => {
  const Icon = visible ? EyeSlashIcon : EyeIcon;
  return <Icon className="h-5 w-5" aria-hidden="true" />;
};

export const UserSettingsForm: React.FC<UserSettingsFormProps> = ({ onSuccess }) => {
  const loadingUser = useRef(false);
  const retryButtonRef = useRef<HTMLButtonElement>(null);
  const usernameInputRef = useRef<HTMLInputElement>(null);

  const [passwordFormData, setPasswordFormData] = useState<UpdatePasswordDto>({
    currentPassword: '',
    newPassword: '',
    confirmPassword: ''
  });

  const [usernameFormData, setUsernameFormData] = useState<UpdateUsernameDto>({
    username: ''
  });

  const [passwordErrors, setPasswordErrors] = useState<Partial<UpdatePasswordDto>>({});
  const [usernameErrors, setUsernameErrors] = useState<Partial<UpdateUsernameDto>>({});
  const [showPassword, setShowPassword] = useState({
    current: false,
    new: false,
    confirm: false
  });

  const { t } = useTranslation();

  const {
    updatePassword,
    updatePasswordLoading,
    updatePasswordError,
    currentPasswordError,
    updatePasswordSuccess,
    clearUpdatePasswordState,
    updateUsername,
    updateUsernameLoading,
    updateUsernameError,
    updateUsernameSuccess,
    clearUpdateUsernameState,
    user,
    loadCurrentUser,
    profileLoading,
    profileError
  } = useAuthStore();

  const visiblePasswordErrors = useMemo(() => ({
    ...passwordErrors,
    currentPassword: passwordErrors.currentPassword || currentPasswordError || undefined,
  }), [passwordErrors, currentPasswordError]);

  /** 重试加载资料并保持键盘焦点在对话框内的处理函数。 */
  const retryProfile = async () => {
    if (profileLoading) return;
    await loadCurrentUser();
    (useAuthStore.getState().user ? usernameInputRef : retryButtonRef).current?.focus();
  };

  useEffect(() => {
    if (!user && !loadingUser.current) {
      loadingUser.current = true;
      void loadCurrentUser().finally(() => {
        loadingUser.current = false;
      });
    }
  }, [user, loadCurrentUser]);

  useEffect(() => {
    if (updatePasswordSuccess) {
      const timer = setTimeout(() => {
        setPasswordFormData({
          currentPassword: '',
          newPassword: '',
          confirmPassword: ''
        });
        onSuccess?.();
      }, 2000);
      return () => clearTimeout(timer);
    }
  }, [updatePasswordSuccess, onSuccess]);

  useEffect(() => {
    if (updateUsernameSuccess) {
      const timer = setTimeout(() => {
        setUsernameFormData({
          username: ''
        });
        onSuccess?.();
      }, 2000);
      return () => clearTimeout(timer);
    }
  }, [updateUsernameSuccess, onSuccess]);

  const handlePasswordInputChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const { name, value } = e.target;
    setPasswordFormData(prev => ({ ...prev, [name]: value }));
    if (passwordErrors[name as keyof UpdatePasswordDto]) {
      setPasswordErrors(prev => ({ ...prev, [name]: undefined }));
    }
    if (updatePasswordError || currentPasswordError) {
      clearUpdatePasswordState();
    }
  };

  const handleUsernameInputChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const { name, value } = e.target;
    setUsernameFormData(prev => ({ ...prev, [name]: value }));
    if (usernameErrors[name as keyof UpdateUsernameDto]) {
      setUsernameErrors(prev => ({ ...prev, [name]: undefined }));
    }
    if (updateUsernameError) {
      clearUpdateUsernameState();
    }
  };

  const togglePasswordVisibility = (field: 'current' | 'new' | 'confirm') => {
    setShowPassword(prev => ({
      ...prev,
      [field]: !prev[field]
    }));
  };

  const validatePasswordForm = (): boolean => {
    const keys = validatePasswordChange(passwordFormData);
    const newErrors: Partial<UpdatePasswordDto> = {};
    if (keys.currentPassword) newErrors.currentPassword = t(keys.currentPassword);
    if (keys.newPassword) newErrors.newPassword = t(keys.newPassword);
    if (keys.confirmPassword) newErrors.confirmPassword = t(keys.confirmPassword);
    setPasswordErrors(newErrors);
    return Object.keys(newErrors).length === 0;
  };

  const validateUsernameForm = (): boolean => {
    const newErrors: Partial<UpdateUsernameDto> = {};
    
    if (!usernameFormData.username) {
      newErrors.username = t('validation.required');
    } else if (usernameFormData.username.length < 3) {
      newErrors.username = t('auth.usernameMinLength');
    } else if (usernameFormData.username.length > 20) {
      newErrors.username = t('auth.usernameMaxLength');
    } else if (!/^[a-zA-Z0-9_]+$/.test(usernameFormData.username)) {
      newErrors.username = t('auth.usernameInvalid');
    }
    
    setUsernameErrors(newErrors);
    return Object.keys(newErrors).length === 0;
  };

  const handlePasswordSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (updatePasswordLoading || updatePasswordSuccess) return;
    if (!validatePasswordForm()) return;
    
    try {
      await updatePassword(passwordFormData);
    } catch (error) {
      reportError('Password change failed', error);
    }
  };

  const handleUsernameSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (updateUsernameLoading || updateUsernameSuccess) return;
    if (!validateUsernameForm()) return;
    
    try {
      await updateUsername(usernameFormData);
    } catch (error) {
      reportError('Username update request failed', error);
    }
  };

  return (
    <TabGroup className="w-full">
      <TabList className="mt-4 flex gap-x-4 border-b border-gray-200 dark:border-gray-700" aria-label={t('auth.userSettings')}>
        <Tab className={tabClassName}>{t('auth.updateUsername')}</Tab>
        <Tab className={tabClassName}>{t('auth.updatePassword')}</Tab>
      </TabList>

      <TabPanels>
        <TabPanel>
          <form onSubmit={(e) => void handleUsernameSubmit(e)} className="mt-4 space-y-4" noValidate>
            <FormErrors errors={usernameErrors} labels={{ username: t('auth.newUsername') }} />
            {updateUsernameSuccess && (
              <div role="status" className="rounded-md bg-success-50 dark:bg-success-900/20 p-4">
                <p className="text-sm text-success-800 dark:text-success-200">
                  {t('auth.usernameUpdatedSuccessfully')}
                </p>
              </div>
            )}

            {user ? (
              <div className="mb-4 p-3 bg-gray-50 dark:bg-gray-700 rounded-md">
                <p className="text-sm text-gray-600 dark:text-gray-300">
                  {t('auth.currentUsernameLabel')}<span className="ms-1 font-medium">{user.username}</span>
                </p>
              </div>
            ) : profileError && (
              <div role="alert" className="error-message mb-4">
                {profileError}
                <button
                  ref={retryButtonRef}
                  type="button"
                  className="ml-2 min-h-11 underline aria-disabled:cursor-not-allowed"
                  aria-disabled={profileLoading}
                  onClick={() => void retryProfile()}
                >
                  {profileLoading ? t('common.loading') : t('common.retry')}
                </button>
              </div>
            )}

            <div>
              <label htmlFor="username" className="field-label">
                {t('auth.newUsername')}
              </label>
              <input
                ref={usernameInputRef}
                type="text"
                id="username"
                name="username"
                autoComplete="username"
                aria-invalid={!!usernameErrors.username}
                aria-describedby={usernameErrors.username ? 'username-error' : undefined}
                value={usernameFormData.username}
                onChange={handleUsernameInputChange}
                className="field"
                placeholder={t('auth.newUsername')}
              />
              {usernameErrors.username && (
                <p id="username-error" className="field-error">{usernameErrors.username}</p>
              )}
              <p className="mt-1 text-xs text-gray-600 dark:text-gray-300">
                {t('auth.usernameRequirements')}
              </p>
            </div>

            {updateUsernameError && (
              <p role="alert" className="error-message">{updateUsernameError}</p>
            )}

            <button
              type="submit"
              disabled={updateUsernameLoading || updateUsernameSuccess}
              className="btn-primary w-full"
            >
              {updateUsernameLoading ? t('common.loading') : t('auth.updateUsername')}
            </button>
          </form>
        </TabPanel>

        <TabPanel>
          <form onSubmit={(e) => void handlePasswordSubmit(e)} className="mt-4 space-y-4" noValidate>
            <FormErrors errors={visiblePasswordErrors} labels={{ currentPassword: t('auth.currentPassword'), newPassword: t('auth.newPassword'), confirmPassword: t('auth.confirmPassword') }} />
            {updatePasswordSuccess && (
              <div role="status" className="rounded-md bg-success-50 dark:bg-success-900/20 p-4">
                <p className="text-sm text-success-800 dark:text-success-200">
                  {t('auth.passwordUpdatedSuccessfully')}
                </p>
              </div>
            )}

            <div>
              <label htmlFor="currentPassword" className="field-label">
                {t('auth.currentPassword')}
              </label>
              <div className="relative">
                <input
                  type={showPassword.current ? 'text' : 'password'}
                  id="currentPassword"
                  name="currentPassword"
                  autoComplete="current-password"
                  aria-invalid={!!visiblePasswordErrors.currentPassword}
                  aria-describedby={visiblePasswordErrors.currentPassword ? 'currentPassword-error' : undefined}
                  value={passwordFormData.currentPassword}
                  onChange={handlePasswordInputChange}
                  className="field pr-12"
                  placeholder={t('auth.currentPassword')}
                />
                <button
                  type="button"
                  aria-label={t('auth.showField', { field: t('auth.currentPassword') })}
                  aria-pressed={showPassword.current}
                  aria-controls="currentPassword"
                  onClick={() => togglePasswordVisibility('current')}
                  className={visibilityToggleClassName}
                >
                  <VisibilityIcon visible={showPassword.current} />
                </button>
              </div>
              {visiblePasswordErrors.currentPassword && (
                <p id="currentPassword-error" className="field-error">{visiblePasswordErrors.currentPassword}</p>
              )}
            </div>

            <div>
              <label htmlFor="newPassword" className="field-label">
                {t('auth.newPassword')}
              </label>
              <div className="relative">
                <input
                  type={showPassword.new ? 'text' : 'password'}
                  id="newPassword"
                  name="newPassword"
                  autoComplete="new-password"
                  aria-invalid={!!passwordErrors.newPassword}
                  aria-describedby={passwordErrors.newPassword ? 'newPassword-error' : undefined}
                  value={passwordFormData.newPassword}
                  onChange={handlePasswordInputChange}
                  className="field pr-12"
                  placeholder={t('auth.newPassword')}
                />
                <button
                  type="button"
                  aria-label={t('auth.showField', { field: t('auth.newPassword') })}
                  aria-pressed={showPassword.new}
                  aria-controls="newPassword"
                  onClick={() => togglePasswordVisibility('new')}
                  className={visibilityToggleClassName}
                >
                  <VisibilityIcon visible={showPassword.new} />
                </button>
              </div>
              {passwordErrors.newPassword && (
                <p id="newPassword-error" className="field-error">{passwordErrors.newPassword}</p>
              )}
              <p className="mt-1 text-xs text-gray-600 dark:text-gray-300">
                {t('auth.passwordRequirements')}
              </p>
            </div>

            <div>
              <label htmlFor="confirmPassword" className="field-label">
                {t('auth.confirmPassword')}
              </label>
              <div className="relative">
                <input
                  type={showPassword.confirm ? 'text' : 'password'}
                  id="confirmPassword"
                  name="confirmPassword"
                  autoComplete="new-password"
                  aria-invalid={!!passwordErrors.confirmPassword}
                  aria-describedby={passwordErrors.confirmPassword ? 'confirmPassword-error' : undefined}
                  value={passwordFormData.confirmPassword}
                  onChange={handlePasswordInputChange}
                  className="field pr-12"
                  placeholder={t('auth.confirmPassword')}
                />
                <button
                  type="button"
                  aria-label={t('auth.showField', { field: t('auth.confirmPassword') })}
                  aria-pressed={showPassword.confirm}
                  aria-controls="confirmPassword"
                  onClick={() => togglePasswordVisibility('confirm')}
                  className={visibilityToggleClassName}
                >
                  <VisibilityIcon visible={showPassword.confirm} />
                </button>
              </div>
              {passwordErrors.confirmPassword && (
                <p id="confirmPassword-error" className="field-error">{passwordErrors.confirmPassword}</p>
              )}
            </div>

            {updatePasswordError && (
              <p role="alert" className="error-message">{updatePasswordError}</p>
            )}

            <button
              type="submit"
              disabled={updatePasswordLoading || updatePasswordSuccess}
              className="btn-primary w-full"
            >
              {updatePasswordLoading ? t('common.loading') : t('auth.updatePassword')}
            </button>
          </form>
        </TabPanel>
      </TabPanels>
    </TabGroup>
  );
};
