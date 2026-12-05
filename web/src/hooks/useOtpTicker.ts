import { useCallback, useEffect, useRef, useState } from 'react';
import type { UserPlatformWithPlatform } from '../types';
import { useUserPlatformsStore } from '../stores/user-platforms.store';
import { tickOtpClock } from '../stores/otp-clock.store';
import { monotonicNow } from '../utils/clock';

/** 自动同步验证码的轮询间隔（毫秒）。 */
const SYNC_INTERVAL_MS = 250;

/** 驱动倒计时时钟与验证码自动刷新，并提供"刷新全部验证码"的手动刷新及其忙碌状态。 */
export function useOtpTicker(userPlatforms: UserPlatformWithPlatform[]) {
  const refreshOTPs = useUserPlatformsStore(state => state.refreshOTPs);
  const [manualRefreshPending, setManualRefreshPending] = useState(false);
  const manualRefreshRef = useRef(false);

  useEffect(() => {
    const synchronize = () => {
      if (document.visibilityState === 'hidden') return;
      tickOtpClock(monotonicNow());
      void refreshOTPs(userPlatforms.map(item => item.id));
    };
    synchronize();
    const timer = window.setInterval(synchronize, SYNC_INTERVAL_MS);
    document.addEventListener('visibilitychange', synchronize);
    window.addEventListener('pageshow', synchronize);
    window.addEventListener('online', synchronize);
    return () => {
      clearInterval(timer);
      document.removeEventListener('visibilitychange', synchronize);
      window.removeEventListener('pageshow', synchronize);
      window.removeEventListener('online', synchronize);
    };
  }, [refreshOTPs, userPlatforms]);

  const refreshAll = useCallback(async () => {
    if (manualRefreshRef.current) return;
    manualRefreshRef.current = true;
    setManualRefreshPending(true);
    try {
      await refreshOTPs(userPlatforms.map(item => item.id), { force: true });
    } finally {
      manualRefreshRef.current = false;
      setManualRefreshPending(false);
    }
  }, [refreshOTPs, userPlatforms]);

  return { refreshAll, manualRefreshPending };
}
