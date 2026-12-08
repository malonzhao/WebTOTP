import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import i18n from '../i18n';
import {
  authService,
  AuthService,
  type ClearSecondaryPasswordDto,
  type SetSecondaryPasswordDto,
  type UpdatePasswordDto,
  type UpdateUsernameDto,
} from '../services/api/auth';
import type { LoginDto } from '../services/api/dto/auth.dto';
import { describeApiError, errorStatus, retryAfterSeconds, type ApiOperation } from '../services/api/errors';
import { clearEndReason, endStoredSession, readEndReason, tokenSubject, type SessionEndReason } from '../services/api/token-storage';
import type { AuthTokens, User } from '../types';
import { reportError } from '../utils/report-error';
import { runBeforeLogout } from './logout-hook';
import { usePrivacyStore } from './privacy.store';
import { useUserPlatformsStore } from './user-platforms.store';

/** localStorage 中每次本地设置、修改或清除二级密码后更新的代数键，其他标签页据此重新加载资料。 */
export const SECONDARY_PASSWORD_KEY = 'secondaryPasswordGeneration';

/** 二级密码验证失败的原因：密码错误、未设置、尝试过多或其他失败。 */
export type SecondaryPasswordFailure = 'wrongPassword' | 'notSet' | 'throttled' | 'failed';

/** 二级密码验证的结果，失败时带本地化提示与 429 的等待秒数。 */
export type SecondaryPasswordVerification =
  | { status: 'verified' }
  | { status: SecondaryPasswordFailure; message: string; retryAfterSeconds: number | null };

/** 认证 store 的状态与操作。 */
export interface AuthState {
  isAuthenticated: boolean;
  isLoading: boolean;
  error: string | null;
  tokens: AuthTokens | null;
  user: User | null;
  unavailable: boolean;
  endReason: SessionEndReason | null;
  profileLoading: boolean;
  profileError: string | null;
  updatePasswordLoading: boolean;
  updatePasswordError: string | null;
  currentPasswordError: string | null;
  updatePasswordSuccess: boolean;
  updateUsernameLoading: boolean;
  updateUsernameError: string | null;
  updateUsernameSuccess: boolean;
  secondaryPasswordLoading: boolean;
  secondaryPasswordError: string | null;
  secondaryPasswordCheckError: string | null;
  secondaryPasswordSuccess: boolean;
  clearSecondaryPasswordLoading: boolean;
  clearSecondaryPasswordError: string | null;
  clearSecondaryPasswordCheckError: string | null;
  clearSecondaryPasswordSuccess: boolean;
  login: (credentials: LoginDto) => Promise<void>;
  adoptTokens: (tokens: AuthTokens) => Promise<void>;
  loadCurrentUser: (options?: { reload?: boolean }) => Promise<void>;
  logout: () => Promise<void>;
  updatePassword: (updatePasswordDto: UpdatePasswordDto) => Promise<void>;
  updateUsername: (updateUsernameDto: UpdateUsernameDto) => Promise<void>;
  setSecondaryPassword: (setSecondaryPasswordDto: SetSecondaryPasswordDto) => Promise<void>;
  clearSecondaryPassword: (clearSecondaryPasswordDto: ClearSecondaryPasswordDto) => Promise<void>;
  verifySecondaryPassword: (secondaryPassword: string) => Promise<SecondaryPasswordVerification>;
  noteSecondaryPasswordNotSet: () => void;
  clearUpdatePasswordState: () => void;
  clearUpdateUsernameState: () => void;
  resetSecondaryPasswordState: () => void;
  resetSettingsDialog: () => void;
  handleTokenExpired: () => void;
  handleSessionEnded: () => void;
}

/** 持久化到 localStorage 的认证状态子集。 */
type PersistedAuthState = Pick<AuthState, 'tokens' | 'isAuthenticated'>;

/** 按操作把 API 错误翻译为当前界面语言的提示。 */
const apiErrorText = (operation: ApiOperation, error: unknown): string => {
  const { key, params } = describeApiError(operation, error);
  return i18n.t(key, params);
};

/** 在本地写入当前用户的二级密码标记，并以一次新的资料请求取代进行中的资料请求。 */
const writeHasSecondaryPassword = (
  set: (partial: Partial<AuthState>) => void,
  get: () => AuthState,
  user: User,
  hasSecondaryPassword: boolean,
): void => {
  const reloading = get().profileLoading;
  profileRequest += 1;
  set({ user: { ...user, hasSecondaryPassword }, profileLoading: false });
  if (reloading) {
    void get().loadCurrentUser({ reload: true });
  }
};

/** 记录发起请求的会话中二级密码已设置或清除，并通知本页与其他标签页。 */
const secondaryPasswordChanged = (
  set: (partial: Partial<AuthState>) => void,
  get: () => AuthState,
  epoch: number,
  hasSecondaryPassword: boolean,
): void => {
  if (epoch !== sessionEpoch) {
    return;
  }
  const { user } = get();
  if (user) {
    writeHasSecondaryPassword(set, get, user, hasSecondaryPassword);
  }
  usePrivacyStore.getState().maskAll({ broadcast: true });
  localStorage.setItem(SECONDARY_PASSWORD_KEY, `${Date.now()}-${Math.random().toString(36).slice(2)}`);
};

/** 各 HTTP 状态码对应的二级密码验证失败原因。 */
const VERIFICATION_FAILURES: Partial<Record<number, SecondaryPasswordFailure>> = {
  403: 'wrongPassword',
  409: 'notSet',
  429: 'throttled',
};

/** 后台登出请求的超时毫秒数。 */
const LOGOUT_TIMEOUT_MS = 5000;

/** 会话结束时清空的认证状态。 */
const signedOutState = {
  isAuthenticated: false,
  unavailable: false,
  tokens: null,
  user: null,
  profileLoading: false,
  profileError: null,
} satisfies Partial<AuthState>;

export const useAuthStore = create<AuthState>()(
  persist<AuthState, [], [], PersistedAuthState>(
    (set, get) => ({
      isAuthenticated: false,
      isLoading: false,
      error: null,
      tokens: null,
      user: null,
      unavailable: false,
      endReason: readEndReason(),
      profileLoading: false,
      profileError: null,
      updatePasswordLoading: false,
      updatePasswordError: null,
      currentPasswordError: null,
      updatePasswordSuccess: false,
      updateUsernameLoading: false,
      updateUsernameError: null,
      updateUsernameSuccess: false,
      secondaryPasswordLoading: false,
      secondaryPasswordError: null,
      secondaryPasswordCheckError: null,
      secondaryPasswordSuccess: false,
      clearSecondaryPasswordLoading: false,
      clearSecondaryPasswordError: null,
      clearSecondaryPasswordCheckError: null,
      clearSecondaryPasswordSuccess: false,

      login: async (credentials) => {
        set({ isLoading: true, error: null });
        try {
          const tokens = await authService.login(credentials);
          AuthService.setTokens(tokens);
          let user: User | null = null;
          try {
            user = await authService.getCurrentUser();
          } catch (error) {
            reportError('Failed to load the profile after signing in', error);
          }
          const current = AuthService.getTokens();
          if (!current) {
            throw new Error('Session ended while signing in');
          }
          clearEndReason();
          sessionEpoch += 1;
          set({
            tokens: current,
            user,
            endReason: null,
            profileError: null,
            unavailable: false,
            isAuthenticated: true,
            isLoading: false
          });
        } catch (error) {
          reportError('Login request failed', error);
          set({
            error: apiErrorText('login', error),
            isLoading: false
          });
          throw error;
        }
      },

      adoptTokens: async (tokens) => {
        const previous = get().tokens?.accessToken;
        if (previous === tokens.accessToken) {
          return;
        }
        set({ tokens });
        const before = previous ? tokenSubject(previous) : null;
        const after = tokenSubject(tokens.accessToken);
        if (before !== null && before === after) {
          return;
        }
        sessionEpoch += 1;
        set({ user: null, profileLoading: false, profileError: null });
        void useUserPlatformsStore.getState().reloadUserPlatforms();
        try {
          const profile = await authService.getCurrentUser();
          if (get().isAuthenticated) {
            set({ user: profile });
          }
        } catch (error) {
          reportError('Failed to load the profile for adopted tokens', error);
        }
      },

      loadCurrentUser: async ({ reload = false } = {}) => {
        const currentState = get();
        if (!reload && (currentState.user || currentState.profileLoading)) {
          return;
        }
        const epoch = sessionEpoch;
        profileRequest += 1;
        const request = profileRequest;
        set({ profileLoading: true });
        try {
          const user = await authService.getCurrentUser();
          if (epoch === sessionEpoch && request === profileRequest) {
            set({ user, profileLoading: false, profileError: null });
          }
        } catch (error) {
          reportError('Failed to load user data', error);
          if (epoch === sessionEpoch && request === profileRequest) {
            set(get().user
              ? { profileLoading: false }
              : { profileLoading: false, profileError: apiErrorText('loadProfile', error) });
          }
        }
      },

      logout: () => {
        try {
          runBeforeLogout();
        } catch (error) {
          reportError('Before-logout hook failed', error);
        }
        const refreshToken = AuthService.getTokens()?.refreshToken ?? get().tokens?.refreshToken;
        endStoredSession('signedOut');
        sessionEpoch += 1;
        set({ ...signedOutState, endReason: 'signedOut' });
        if (refreshToken) {
          void authService.logout(refreshToken, LOGOUT_TIMEOUT_MS).catch((error: unknown) => {
            reportError('Background logout request failed', error);
          });
        }
        return Promise.resolve();
      },

      updatePassword: async (updatePasswordDto) => {
        if (get().updatePasswordLoading || get().updatePasswordSuccess) {
          return;
        }
        const visit = settingsDialogVisit;
        set({
          updatePasswordLoading: true,
          updatePasswordError: null,
          currentPasswordError: null,
          updatePasswordSuccess: false,
        });
        try {
          const { accessToken, refreshToken } = await authService.updatePassword(updatePasswordDto);
          const tokens = { accessToken, refreshToken };
          AuthService.setTokens(tokens);
          set({
            tokens,
            updatePasswordLoading: false,
            updatePasswordSuccess: visit === settingsDialogVisit,
          });
        } catch (error) {
          const { key, params } = describeApiError('changePassword', error);
          set(visit !== settingsDialogVisit ? {
            updatePasswordLoading: false,
          } : key === 'auth.currentPasswordIncorrect' ? {
            currentPasswordError: i18n.t(key, params),
            updatePasswordLoading: false,
          } : {
            updatePasswordError: i18n.t(key, params),
            updatePasswordLoading: false,
          });
          throw error;
        }
      },

      updateUsername: async (updateUsernameDto) => {
        if (get().updateUsernameLoading || get().updateUsernameSuccess) {
          return;
        }
        const visit = settingsDialogVisit;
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
              updateUsernameSuccess: visit === settingsDialogVisit,
            });
          } else {
            set({
              updateUsernameLoading: false,
              updateUsernameSuccess: visit === settingsDialogVisit,
            });
          }
        } catch (error) {
          set({
            updateUsernameError: visit === settingsDialogVisit
              ? apiErrorText('changeUsername', error)
              : null,
            updateUsernameLoading: false,
          });
          throw error;
        }
      },

      setSecondaryPassword: async (setSecondaryPasswordDto) => {
        if (get().secondaryPasswordLoading) {
          return;
        }
        const visit = settingsDialogVisit;
        const epoch = sessionEpoch;
        set({
          secondaryPasswordLoading: true,
          secondaryPasswordError: null,
          secondaryPasswordCheckError: null,
          secondaryPasswordSuccess: false,
        });
        try {
          await authService.setSecondaryPassword(setSecondaryPasswordDto);
          secondaryPasswordChanged(set, get, epoch, true);
          set(visit === settingsDialogVisit ? {
            secondaryPasswordLoading: false,
            secondaryPasswordSuccess: true,
            clearSecondaryPasswordError: null,
            clearSecondaryPasswordCheckError: null,
            clearSecondaryPasswordSuccess: false,
          } : {
            secondaryPasswordLoading: false,
          });
        } catch (error) {
          const operation: ApiOperation = setSecondaryPasswordDto.currentSecondaryPassword === undefined
            ? 'setSecondaryPasswordWithPassword'
            : 'setSecondaryPasswordWithSecondaryPassword';
          const message = apiErrorText(operation, error);
          set(visit !== settingsDialogVisit ? {
            secondaryPasswordLoading: false,
          } : errorStatus(error) === 403 ? {
            secondaryPasswordCheckError: message,
            secondaryPasswordLoading: false,
          } : {
            secondaryPasswordError: message,
            secondaryPasswordLoading: false,
          });
          throw error;
        }
      },

      clearSecondaryPassword: async (clearSecondaryPasswordDto) => {
        if (get().clearSecondaryPasswordLoading) {
          return;
        }
        const visit = settingsDialogVisit;
        const epoch = sessionEpoch;
        set({
          clearSecondaryPasswordLoading: true,
          clearSecondaryPasswordError: null,
          clearSecondaryPasswordCheckError: null,
          clearSecondaryPasswordSuccess: false,
        });
        try {
          await authService.clearSecondaryPassword(clearSecondaryPasswordDto);
          secondaryPasswordChanged(set, get, epoch, false);
          set(visit === settingsDialogVisit ? {
            clearSecondaryPasswordLoading: false,
            clearSecondaryPasswordSuccess: true,
            secondaryPasswordError: null,
            secondaryPasswordCheckError: null,
            secondaryPasswordSuccess: false,
          } : {
            clearSecondaryPasswordLoading: false,
          });
        } catch (error) {
          const message = apiErrorText('clearSecondaryPassword', error);
          set(visit !== settingsDialogVisit ? {
            clearSecondaryPasswordLoading: false,
          } : errorStatus(error) === 403 ? {
            clearSecondaryPasswordCheckError: message,
            clearSecondaryPasswordLoading: false,
          } : {
            clearSecondaryPasswordError: message,
            clearSecondaryPasswordLoading: false,
          });
          throw error;
        }
      },

      verifySecondaryPassword: async (secondaryPassword) => {
        const epoch = sessionEpoch;
        try {
          const { revealGrant } = await authService.verifySecondaryPassword({ secondaryPassword });
          if (epoch !== sessionEpoch) {
            return { status: 'failed', message: apiErrorText('verifySecondaryPassword', null), retryAfterSeconds: null };
          }
          const { user } = get();
          if (epoch === sessionEpoch && user && !user.hasSecondaryPassword) {
            writeHasSecondaryPassword(set, get, user, true);
          }
          usePrivacyStore.getState().openWindow(revealGrant);
          return { status: 'verified' };
        } catch (error) {
          reportError('Secondary password verification failed', error);
          const status = errorStatus(error);
          const failure = (status === undefined ? undefined : VERIFICATION_FAILURES[status]) ?? 'failed';
          const { user } = get();
          if (epoch === sessionEpoch && failure === 'notSet' && user?.hasSecondaryPassword) {
            writeHasSecondaryPassword(set, get, user, false);
          }
          return {
            status: failure,
            message: apiErrorText('verifySecondaryPassword', error),
            retryAfterSeconds: retryAfterSeconds(error),
          };
        }
      },

      noteSecondaryPasswordNotSet: () => {
        const { user } = get();
        if (user?.hasSecondaryPassword) {
          writeHasSecondaryPassword(set, get, user, false);
        }
      },

      clearUpdatePasswordState: () => set({
        updatePasswordError: null,
        currentPasswordError: null,
        updatePasswordSuccess: false,
      }),

      clearUpdateUsernameState: () => set({
        updateUsernameError: null,
        updateUsernameSuccess: false,
      }),

      resetSecondaryPasswordState: () => set({
        secondaryPasswordError: null,
        secondaryPasswordCheckError: null,
        secondaryPasswordSuccess: false,
        clearSecondaryPasswordError: null,
        clearSecondaryPasswordCheckError: null,
        clearSecondaryPasswordSuccess: false,
      }),

      resetSettingsDialog: () => {
        settingsDialogVisit += 1;
        set({
          profileError: null,
          updatePasswordError: null,
          currentPasswordError: null,
          updatePasswordSuccess: false,
          updateUsernameError: null,
          updateUsernameSuccess: false,
          secondaryPasswordError: null,
          secondaryPasswordCheckError: null,
          secondaryPasswordSuccess: false,
          clearSecondaryPasswordError: null,
          clearSecondaryPasswordCheckError: null,
          clearSecondaryPasswordSuccess: false,
        });
      },

      handleTokenExpired: () => {
        sessionEpoch += 1;
        set({ ...signedOutState, endReason: endStoredSession('expired') });
      },

      handleSessionEnded: () => {
        sessionEpoch += 1;
        set({ ...signedOutState, endReason: readEndReason() ?? 'expired' });
      },
    }),
    {
      name: 'auth-storage',
      partialize: (state) => ({
        tokens: state.tokens,
        isAuthenticated: state.isAuthenticated,
      }),
    }
  )
);
/** 设置对话框已打开的次数。 */
let settingsDialogVisit = 0;
/** 本标签页会话或其用户每次变化时递增的序号。 */
let sessionEpoch = 0;
/** 每次发出资料请求时递增的序号，只有最新一次请求的结果会写入。 */
let profileRequest = 0;
/** 进行中或已完成的启动会话校验。 */
let authInitialization: Promise<void> | null = null;

/** 启动时校验已存储的会话并据此设置认证状态。 */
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
        if (useAuthStore.getState().isAuthenticated) {
          useAuthStore.getState().handleTokenExpired();
        } else {
          AuthService.clearTokens();
          sessionEpoch += 1;
          useAuthStore.setState({ ...signedOutState, endReason: readEndReason() });
        }
        return;
      }
      const user = await authService.getCurrentUser();
      const tokens = AuthService.getTokens();
      if (!tokens) {
        useAuthStore.getState().handleTokenExpired();
        return;
      }
      clearEndReason();
      useAuthStore.setState({
        tokens,
        user,
        endReason: null,
        unavailable: false,
        isAuthenticated: true
      });
    } catch (error) {
      reportError('Auth initialization failed', error);
      const tokens = AuthService.getTokens();
      if (tokens) {
        authInitialization = null;
        useAuthStore.setState({ tokens, unavailable: true });
        return;
      }
      useAuthStore.getState().handleTokenExpired();
    }
  });
  return authInitialization;
};
