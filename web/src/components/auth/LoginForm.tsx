import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useAuthStore } from '../../stores/auth.store';
import { FormErrors } from '../common/FormErrors';
import { VisibilityToggle } from '../common/VisibilityToggle';
import { validateLogin } from '../../utils/validation';
import type { LoginDto } from '../../services/api/dto/auth.dto';

export const LoginForm: React.FC = () => {
  const [formData, setFormData] = useState<LoginDto>({
    username: '',
    password: ''
  });
  const [showPassword, setShowPassword] = useState(false);
  const [errors, setErrors] = useState<Partial<LoginDto>>({});
  const { t } = useTranslation();
  
  const { login, isLoading, error, endReason } = useAuthStore();

  const handleInputChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const { name, value } = e.target;
    setFormData(prev => ({ ...prev, [name]: value }));
    if (errors[name as keyof LoginDto]) {
      setErrors(prev => ({ ...prev, [name]: undefined }));
    }
  };

  const validateForm = (): boolean => {
    const keys = validateLogin(formData);
    const newErrors: Partial<LoginDto> = {};
    if (keys.username) newErrors.username = t(keys.username);
    if (keys.password) newErrors.password = t(keys.password);
    setErrors(newErrors);
    return Object.keys(newErrors).length === 0;
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    
    if (!validateForm()) return;
    
    try {
      await login(formData);
    } catch {
      return;
    }
  };

  return (
    <div className="w-full max-w-md transform overflow-hidden rounded-2xl bg-white dark:bg-gray-800 p-6 text-left align-middle shadow-xl">
      <h2 className="text-lg font-medium leading-6 text-gray-900 dark:text-gray-100 text-center">
        {t('auth.login')}
      </h2>

      {endReason === 'expired' && (
        <p className="info-message mt-4">{t('auth.sessionExpired')}</p>
      )}

      <form onSubmit={(e) => void handleSubmit(e)} className="mt-4 space-y-4" noValidate>
        <FormErrors errors={errors} labels={{ username: t('auth.username'), password: t('auth.password') }} />
        <div>
          <label htmlFor="username" className="field-label">
            {t('auth.username')}
          </label>
          <input
            type="text"
            id="username"
            name="username"
            autoComplete="username"
            aria-invalid={!!errors.username}
            aria-describedby={errors.username ? 'username-error' : undefined}
            value={formData.username}
            onChange={handleInputChange}
            className="field"
            placeholder={t('auth.username')}
          />
          {errors.username && (
            <p id="username-error" className="field-error">{errors.username}</p>
          )}
        </div>

        <div>
          <label htmlFor="password" className="field-label">
            {t('auth.password')}
          </label>
          <div className="relative">
            <input
              type={showPassword ? 'text' : 'password'}
              id="password"
              name="password"
              autoComplete="current-password"
              aria-invalid={!!errors.password}
              aria-describedby={errors.password ? 'password-error' : undefined}
              value={formData.password}
              onChange={handleInputChange}
              className="field pr-12"
              placeholder={t('auth.password')}
            />
            <VisibilityToggle
              shown={showPassword}
              onToggle={() => setShowPassword(prev => !prev)}
              field={t('auth.password')}
              controls="password"
            />
          </div>
          {errors.password && (
            <p id="password-error" className="field-error">{errors.password}</p>
          )}
        </div>

        {error && (
          <p role="alert" className="error-message">{error}</p>
        )}

        <button type="submit" disabled={isLoading} className="btn-primary w-full">
          {isLoading ? t('common.loading') : t('auth.login')}
        </button>
      </form>
    </div>
  );
};
