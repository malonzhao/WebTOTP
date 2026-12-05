import { useEffect, useRef, useState } from 'react';
import { Routes, Route, Navigate } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { useAuthStore, initializeAuthState } from './stores/auth.store';
import { startThemeSync } from './theme';
import Dashboard from './pages/Dashboard';
import { LoginForm } from './components/auth/LoginForm';
import LanguageSwitcher from './components/common/LanguageSwitcher';
import ThemeSwitcher from './components/common/ThemeSwitcher';
import { reportError } from './utils/report-error';

function App() {
  const { isAuthenticated, unavailable } = useAuthStore();
  const { t } = useTranslation();
  const [authInitializing, setAuthInitializing] = useState(true);
  const [retrying, setRetrying] = useState(false);
  const retryButton = useRef<HTMLButtonElement>(null);
  const showUnavailable = !authInitializing && unavailable;

  useEffect(() => {
    const stopThemeSync = startThemeSync();
    initializeAuthState()
      .catch(e => {
        reportError('Failed to initialize authentication state', e);
      })
      .finally(() => {
        setAuthInitializing(false);
      });
    return stopThemeSync;
  }, []);

  useEffect(() => {
    if (showUnavailable && !retrying) {
      retryButton.current?.focus();
    }
  }, [showUnavailable, retrying]);

  const retryInitialization = () => {
    setRetrying(true);
    initializeAuthState()
      .catch(e => {
        reportError('Failed to initialize authentication state', e);
      })
      .finally(() => {
        setRetrying(false);
      });
  };

  if (authInitializing) {
    return (
      <div className="min-h-screen bg-gray-50 dark:bg-gray-900 flex items-center justify-center">
        <div className="text-center" role="status">
          <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-primary-600 mx-auto"></div>
          <p className="mt-2 text-gray-600 dark:text-gray-400">{t('common.loading')}</p>
        </div>
      </div>
    );
  }

  if (showUnavailable) {
    return (
      <div className="min-h-screen bg-gray-50 dark:bg-gray-900 flex items-center justify-center">
        <div className="max-w-md w-full space-y-8 p-8">
          <div>
            <img src="/favicon.svg" alt="" className="mx-auto h-12 w-12" />
            <h1 className="mt-3 text-3xl font-bold text-center text-gray-900 dark:text-gray-100">
              {t('common.appName')}
            </h1>
          </div>
          <div className="error-message" role="alert">
            {t('auth.serverUnavailable')}
          </div>
          <button
            ref={retryButton}
            type="button"
            className="btn-primary w-full"
            onClick={retryInitialization}
            disabled={retrying}
          >
            {retrying ? t('common.loading') : t('common.retry')}
          </button>
        </div>
      </div>
    );
  }

  if (!isAuthenticated) {
    return (
      <div className="min-h-screen bg-gray-50 dark:bg-gray-900 flex flex-col">
        <div className="flex justify-end gap-2 p-4">
          <LanguageSwitcher />
          <ThemeSwitcher />
        </div>
        <div className="flex flex-1 items-center justify-center">
          <div className="max-w-md w-full space-y-8 p-8">
            <div>
              <img src="/favicon.svg" alt="" className="mx-auto h-12 w-12" />
              <h1 className="mt-3 text-3xl font-bold text-center text-gray-900 dark:text-gray-100">
                {t('common.appName')}
              </h1>
            </div>
            <LoginForm />
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="App bg-gray-50 dark:bg-gray-900 min-h-screen">
      <Routes>
        <Route path="/" element={<Dashboard />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </div>
  );
}

export default App;
