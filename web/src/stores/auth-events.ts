import type { AuthTokens } from '../types';
import { AUTH_GENERATION_KEY, readStoredTokens } from '../services/api/token-storage';
import { useAuthStore } from './auth.store';

/** 订阅本标签页的令牌事件与其他标签页的令牌变化，把它们同步到认证 store，返回取消订阅函数。 */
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
    if (key !== AUTH_GENERATION_KEY && key !== null) {
      return;
    }
    if (!useAuthStore.getState().isAuthenticated) {
      return;
    }
    const tokens = readStoredTokens();
    if (tokens) {
      void useAuthStore.getState().adoptTokens(tokens);
    } else {
      useAuthStore.setState({ isAuthenticated: false, unavailable: false, tokens: null, user: null });
    }
  };

  window.addEventListener('auth-token-expired', expire);
  window.addEventListener('auth-tokens-refreshed', refresh);
  window.addEventListener('auth-tokens-adopted', adopt);
  window.addEventListener('storage', synchronize);
  return () => {
    window.removeEventListener('auth-token-expired', expire);
    window.removeEventListener('auth-tokens-refreshed', refresh);
    window.removeEventListener('auth-tokens-adopted', adopt);
    window.removeEventListener('storage', synchronize);
  };
}
