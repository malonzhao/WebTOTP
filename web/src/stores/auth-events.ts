import type { AuthTokens } from '../types';
import { AUTH_GENERATION_KEY, END_REASON_KEY, readEndReason, readStoredTokens } from '../services/api/token-storage';
import { SECONDARY_PASSWORD_KEY, useAuthStore } from './auth.store';

/** 订阅本标签页的令牌事件与其他标签页的令牌及二级密码变化，把它们同步到认证 store，返回取消订阅函数。 */
export function registerAuthEvents(): () => void {
  const expire = () => useAuthStore.getState().handleTokenExpired();
  const refresh = (event: Event) => {
    const tokens = (event as CustomEvent<AuthTokens>).detail;
    useAuthStore.setState({ tokens });
  };
  const adopt = (event: Event) => {
    const tokens = (event as CustomEvent<AuthTokens>).detail;
    void useAuthStore.getState().adoptTokens(tokens);
  };
  const synchronize = (event: Event) => {
    const { key } = event as StorageEvent;
    if (key !== AUTH_GENERATION_KEY && key !== END_REASON_KEY && key !== null) {
      return;
    }
    if (!useAuthStore.getState().isAuthenticated) {
      useAuthStore.setState({ endReason: readEndReason() });
      return;
    }
    if (key === END_REASON_KEY) {
      return;
    }
    const tokens = readStoredTokens();
    if (tokens) {
      void useAuthStore.getState().adoptTokens(tokens);
    } else {
      useAuthStore.getState().handleSessionEnded();
    }
  };

  const reloadProfile = (event: Event) => {
    if ((event as StorageEvent).key === SECONDARY_PASSWORD_KEY && useAuthStore.getState().isAuthenticated) {
      void useAuthStore.getState().loadCurrentUser({ reload: true });
    }
  };

  window.addEventListener('auth-token-expired', expire);
  window.addEventListener('auth-tokens-refreshed', refresh);
  window.addEventListener('auth-tokens-adopted', adopt);
  window.addEventListener('storage', synchronize);
  window.addEventListener('storage', reloadProfile);
  return () => {
    window.removeEventListener('auth-token-expired', expire);
    window.removeEventListener('auth-tokens-refreshed', refresh);
    window.removeEventListener('auth-tokens-adopted', adopt);
    window.removeEventListener('storage', synchronize);
    window.removeEventListener('storage', reloadProfile);
  };
}
