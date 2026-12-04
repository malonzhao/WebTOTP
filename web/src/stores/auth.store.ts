import { AxiosHeaders } from 'axios';
import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import i18n from '../i18n';
import { authService, AuthService } from '../services/api/auth';

/** 把登录 429 响应的 Retry-After 转成本地化的等待提示，无有效整数秒时返回 null。 */
const throttledLoginMessage = (error: any): string | null => {
  if (error?.response?.status !== 429) {
    return null;
  }
  const retryAfter = String(AxiosHeaders.from(error.response.headers).get('Retry-After') ?? '').trim();
  const seconds = Number(retryAfter);
  if (!/^\d+$/.test(retryAfter) || !Number.isSafeInteger(seconds)) {
    return null;
  }
  const unit = seconds < 60 ? 'second' : 'minute';
  const value = seconds < 60 ? seconds : Math.ceil(seconds / 60);
  const wait = new Intl.NumberFormat(i18n.language, { style: 'unit', unit, unitDisplay: 'long' }).format(value);
  return i18n.t('auth.tooManyAttempts', { wait });
};

export const useAuthStore: any = create(
  persist(
    (set: any, get: any) => ({
      isAuthenticated: false,
      isLoading: false,
      error: null,
      tokens: null,
      user: null,
      updatePasswordLoading: false,
      updatePasswordError: null,
      updatePasswordSuccess: false,
      updateUsernameLoading: false,
      updateUsernameError: null,
      updateUsernameSuccess: false,

      login: async (credentials: any) => {
        set({ isLoading: true, error: null });
        try {
          const tokens = await authService.login(credentials);
          AuthService.setTokens(tokens);
          set({
            tokens,
            isAuthenticated: true,
            isLoading: false
          });
        } catch (error: any) {
          set({
            error: throttledLoginMessage(error) ?? (error.response?.data?.message || 'Login failed'),
            isLoading: false
          });
          throw error;
        }
      },

      loadCurrentUser: async () => {
        const currentState = get();
        if (currentState.user) {
          return;
        }
        try {
          const user = await authService.getCurrentUser();
          set({ user });
        } catch (error: any) {
          console.error('Failed to load user data:', error);
        }
      },

      logout: async () => {
        try {
          const tokens = get().tokens;
          if (tokens?.refreshToken) {
            await authService.logout(tokens.refreshToken);
          }
          AuthService.clearTokens();
          set({
            tokens: null,
            isAuthenticated: false,
            user: null
          });
        } catch {
          AuthService.clearTokens();
          set({
            tokens: null,
            isAuthenticated: false,
            user: null
          });
        }
      },

      updatePassword: async (updatePasswordDto: any) => {
        set({
          updatePasswordLoading: true,
          updatePasswordError: null,
          updatePasswordSuccess: false,
        });
        try {
          const { accessToken, refreshToken } = await authService.updatePassword(updatePasswordDto);
          const tokens = { accessToken, refreshToken };
          AuthService.setTokens(tokens);
          set({
            tokens,
            updatePasswordLoading: false,
            updatePasswordSuccess: true,
          });
        } catch (error: any) {
          set({
            updatePasswordError: error.response?.data?.message || 'Password update failed',
            updatePasswordLoading: false,
          });
          throw error;
        }
      },

      updateUsername: async (updateUsernameDto: any) => {
        set({
          updateUsernameLoading: true,
          updateUsernameError: null,
          updateUsernameSuccess: false,
        });
        try {
          await authService.updateUsername(updateUsernameDto);
          const currentState = get();
          if (currentState.user) {
            set({
              user: { ...currentState.user, username: updateUsernameDto.username },
              updateUsernameLoading: false,
              updateUsernameSuccess: true,
            });
          } else {
            set({
              updateUsernameLoading: false,
              updateUsernameSuccess: true,
            });
          }
        } catch (error: any) {
          set({
            updateUsernameError: error.response?.data?.message || 'Username update failed',
            updateUsernameLoading: false,
          });
          throw error;
        }
      },

      clearUpdatePasswordState: () => set({
        updatePasswordError: null,
        updatePasswordSuccess: false,
      }),

      clearUpdateUsernameState: () => set({
        updateUsernameError: null,
        updateUsernameSuccess: false,
      }),

      handleTokenExpired: () => {
        AuthService.clearTokens();
        set({
          isAuthenticated: false,
          tokens: null,
          user: null,
        });
      },
    }),
    {
      name: 'auth-storage',
      partialize: (state: any) => ({
        tokens: state.tokens,
        isAuthenticated: state.isAuthenticated,
      }),
    }
  )
);
let authInitialization: Promise<void> | null = null;
export const initializeAuthState = (): Promise<void> => {
  if (typeof window === 'undefined') {
    return Promise.resolve();
  }

  if (authInitialization) {
    return authInitialization;
  }

  authInitialization = Promise.resolve().then(async () => {
    try {
      if (!AuthService.getTokens()) {
        useAuthStore.getState().handleTokenExpired();
        return;
      }
      const user = await authService.getCurrentUser();
      const tokens = AuthService.getTokens();
      if (!tokens) {
        useAuthStore.getState().handleTokenExpired();
        return;
      }
      useAuthStore.setState({
        tokens,
        user,
        isAuthenticated: true
      });
    } catch (e) {
      console.error('Auth initialization failed:', e);
      useAuthStore.getState().handleTokenExpired();
    }
  });
  return authInitialization;
};
