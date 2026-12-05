import axios, { AxiosError, AxiosInstance, AxiosRequestConfig, AxiosResponse, InternalAxiosRequestConfig } from 'axios';
import i18n from '../../i18n';
import type { AuthTokens } from '../../types';
import { reportError } from '../../utils/report-error';
import { AUTH_GENERATION_KEY, endStoredSession, readStoredTokens, writeStoredTokens } from './token-storage';

/** API 请求的基础地址，未配置时为同源的 /api。 */
export const apiBaseURL: string = import.meta.env.VITE_API_BASE_URL || '/api';

/** 刷新被 401 拒绝后等待其他标签页写入新令牌的时长与轮询间隔。 */
export const refreshRaceTiming = { waitMs: 2000, pollMs: 100 };

/** 服务器无响应（网络错误、超时）或返回 5xx 时抛出的错误，不代表会话失效。 */
export class ServerUnavailableError extends Error {
  readonly cause: unknown;

  constructor(cause: unknown) {
    super('Server unavailable');
    this.name = 'ServerUnavailableError';
    this.cause = cause;
  }
}

/** 判断错误是否为无响应或 5xx 的请求失败。 */
export function isTransientFailure(error: unknown): boolean {
  if (error instanceof ServerUnavailableError) {
    return true;
  }
  if (!axios.isAxiosError(error)) {
    return false;
  }
  const status = error.response?.status;
  return status === undefined || status >= 500;
}

/** 把无响应或 5xx 的请求失败包装为 ServerUnavailableError，其他错误原样返回。 */
export function asServerUnavailable(error: unknown): unknown {
  if (error instanceof ServerUnavailableError || !isTransientFailure(error)) {
    return error;
  }
  return new ServerUnavailableError(error);
}

/** 带有“已重试过一次”标记的请求配置。 */
type RetriableRequestConfig = InternalAxiosRequestConfig & { _retry?: boolean };

class ApiClient {
  private client: AxiosInstance;
  private baseURL: string;
  private refreshRequest: Promise<AuthTokens> | null = null;

  constructor() {
    this.baseURL = apiBaseURL;
    this.client = axios.create({
      baseURL: this.baseURL,
      timeout: 10000,
      headers: {
        'Content-Type': 'application/json',
      },
    });

    this.setupInterceptors();
  }

  private expireAuthentication(): void {
    endStoredSession('expired');
    window.dispatchEvent(new CustomEvent('auth-token-expired'));
  }

  private announceTokens(tokens: AuthTokens): void {
    window.dispatchEvent(new CustomEvent('auth-tokens-refreshed', { detail: tokens }));
  }

  private adoptTokens(tokens: AuthTokens): void {
    window.dispatchEvent(new CustomEvent('auth-tokens-adopted', { detail: tokens }));
  }

  private async revokeRefreshToken(refreshToken: string): Promise<void> {
    try {
      await this.client.post('/auth/logout', { refreshToken });
    } catch (error) {
      reportError('Failed to revoke a token refreshed after sign-out', error);
    }
  }

  private async requestRefresh(): Promise<AuthTokens> {
    const refreshToken = localStorage.getItem('refreshToken');
    if (!refreshToken) {
      this.expireAuthentication();
      throw new Error('No refresh token available');
    }

    let data: AuthTokens;
    try {
      ({ data } = await this.client.post<AuthTokens>('/auth/refresh', { refreshToken }));
    } catch (error) {
      if (axios.isAxiosError(error) && error.response?.status === 401) {
        const adopted = await this.waitForOtherTabTokens(refreshToken);
        if (adopted) {
          this.adoptTokens(adopted);
          return adopted;
        }
        this.expireAuthentication();
      }
      throw asServerUnavailable(error);
    }

    const stored = readStoredTokens();
    if (!stored) {
      await this.revokeRefreshToken(data.refreshToken);
      this.expireAuthentication();
      throw new Error('Session ended during token refresh');
    }
    if (stored.refreshToken !== refreshToken) {
      this.adoptTokens(stored);
      return stored;
    }
    writeStoredTokens(data);
    this.announceTokens(data);
    return data;
  }

  private waitForOtherTabTokens(sentRefreshToken: string): Promise<AuthTokens | null> {
    return new Promise(resolve => {
      const finish = (tokens: AuthTokens | null) => {
        clearInterval(poll);
        clearTimeout(timeout);
        window.removeEventListener('storage', onStorage);
        resolve(tokens);
      };
      const check = () => {
        const stored = readStoredTokens();
        if (!stored) {
          finish(null);
        } else if (stored.refreshToken !== sentRefreshToken) {
          finish(stored);
        }
      };
      const onStorage = (event: Event) => {
        const { key } = event as StorageEvent;
        if (key === AUTH_GENERATION_KEY || key === null) {
          check();
        }
      };
      const poll = setInterval(check, refreshRaceTiming.pollMs);
      const timeout = setTimeout(() => finish(null), refreshRaceTiming.waitMs);
      window.addEventListener('storage', onStorage);
      check();
    });
  }

  private refreshTokens(): Promise<AuthTokens> {
    if (!this.refreshRequest) {
      this.refreshRequest = this.requestRefresh().finally(() => {
        this.refreshRequest = null;
      });
    }
    return this.refreshRequest;
  }

  private setupInterceptors(): void {
    this.client.interceptors.request.use((config) => {
      const token = localStorage.getItem('accessToken');
      if (token) {
        config.headers.Authorization = `Bearer ${token}`;
      }
      if (i18n.language) {
        config.headers['Accept-Language'] = i18n.language;
      }
      return config;
    });

    this.client.interceptors.response.use(
      (response: AxiosResponse) => response,
      async (error: AxiosError) => {
        const originalRequest = error.config as RetriableRequestConfig | undefined;
        if (error.response?.status !== 401 || !originalRequest ||
            originalRequest.url?.includes('/auth') || originalRequest._retry) {
          return Promise.reject(error);
        }
        originalRequest._retry = true;

        let accessToken = localStorage.getItem('accessToken');
        if (!accessToken || originalRequest.headers.Authorization === `Bearer ${accessToken}`) {
          ({ accessToken } = await this.refreshTokens());
        }
        originalRequest.headers.Authorization = `Bearer ${accessToken}`;
        return this.client(originalRequest);
      }
    );
  }

  public async get<T>(url: string, config?: AxiosRequestConfig): Promise<T> {
    const response = await this.client.get<T>(url, config);
    return response.data;
  }

  public async post<T>(url: string, data?: unknown, config?: AxiosRequestConfig): Promise<T> {
    const response = await this.client.post<T>(url, data, config);
    return response.data;
  }

  public async put<T>(url: string, data?: unknown, config?: AxiosRequestConfig): Promise<T> {
    const response = await this.client.put<T>(url, data, config);
    return response.data;
  }

  public async delete<T>(url: string, config?: AxiosRequestConfig): Promise<T> {
    const response = await this.client.delete<T>(url, config);
    return response.data;
  }

  public async patch<T>(url: string, data?: unknown, config?: AxiosRequestConfig): Promise<T> {
    const response = await this.client.patch<T>(url, data, config);
    return response.data;
  }
}

export const apiClient = new ApiClient();
