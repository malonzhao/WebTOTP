import axios, { AxiosHeaders, type RawAxiosHeaders } from 'axios';
import { ServerUnavailableError } from './client';

/** 会向用户展示错误的 API 操作。 */
export type ApiOperation =
  | 'login'
  | 'loadProfile'
  | 'changePassword'
  | 'changeUsername'
  | 'loadPlatforms'
  | 'createPlatform'
  | 'updatePlatform'
  | 'deletePlatform'
  | 'loadBindings'
  | 'loadMoreBindings'
  | 'createBinding'
  | 'updateBinding'
  | 'deleteBinding'
  | 'generateCodes';

/** 用于展示 API 错误的 i18n 键与插值参数。 */
export interface ApiErrorDescription {
  key: string;
  params?: Record<string, unknown>;
}

/** 各操作在没有更具体提示时使用的兜底 i18n 键。 */
const FALLBACK_KEYS: Record<ApiOperation, string> = {
  login: 'auth.loginFailed',
  loadProfile: 'errors.loadProfileFailed',
  changePassword: 'errors.updatePasswordFailed',
  changeUsername: 'errors.updateUsernameFailed',
  loadPlatforms: 'errors.loadPlatformsFailed',
  createPlatform: 'errors.createPlatformFailed',
  updatePlatform: 'errors.updatePlatformFailed',
  deletePlatform: 'errors.deletePlatformFailed',
  loadBindings: 'errors.loadUserPlatformsFailed',
  loadMoreBindings: 'errors.loadMoreFailed',
  createBinding: 'errors.createUserPlatformFailed',
  updateBinding: 'errors.updateUserPlatformFailed',
  deleteBinding: 'errors.deleteUserPlatformFailed',
  generateCodes: 'errors.generateOTPFailed',
};

/** 各操作已知响应状态码对应的专门 i18n 键。 */
const STATUS_KEYS: Partial<Record<ApiOperation, Partial<Record<number, string>>>> = {
  changePassword: { 400: 'errors.newPasswordRejected', 401: 'auth.currentPasswordIncorrect' },
  changeUsername: { 409: 'errors.usernameTaken' },
  createPlatform: { 409: 'errors.platformExists' },
  updatePlatform: { 404: 'errors.platformNotFound', 409: 'errors.platformExists' },
  deletePlatform: { 404: 'errors.platformNotFound', 409: 'platforms.inUse' },
  createBinding: { 400: 'errors.secretRejected', 404: 'errors.platformNotFound', 409: 'errors.bindingExists' },
  updateBinding: { 404: 'errors.bindingNotFound', 409: 'errors.bindingExists' },
  deleteBinding: { 404: 'errors.bindingNotFound' },
};

/** 服务端以该消息表示被引用的平台不存在。 */
const PLATFORM_NOT_FOUND_MESSAGE = 'Platform not found';

/** 原样展示服务端已本地化消息时使用的 i18n 键。 */
const SERVER_MESSAGE_KEY = 'errors.serverMessage';

/** 请求错误中映射需要读取的响应部分。 */
type ErrorResponse = { status?: number; headers?: AxiosHeaders | RawAxiosHeaders; data?: { message?: unknown } };

/** 返回请求错误携带的响应，ServerUnavailableError 取其原因中的响应。 */
function responseOf(error: unknown): ErrorResponse | undefined {
  const source = error instanceof ServerUnavailableError ? error.cause : error;
  return (source as { response?: ErrorResponse } | null)?.response;
}

/** 判断错误是否为没有收到任何响应的请求失败。 */
function isNetworkFailure(error: unknown): boolean {
  const source = error instanceof ServerUnavailableError ? error.cause : error;
  return axios.isAxiosError(source) && !source.response;
}

/** 返回服务端消息中的非空字符串，其他形式返回 null。 */
function serverMessage(response: ErrorResponse): string | null {
  const message = response.data?.message;
  return typeof message === 'string' && message.trim() ? message : null;
}

/** 把登录 429 响应的 Retry-After 转成等待时长插值参数，无有效整数秒时返回 null。 */
function waitParams(response: ErrorResponse): Record<string, unknown> | null {
  const retryAfter = String(AxiosHeaders.from(response.headers).get('Retry-After') ?? '').trim();
  const seconds = Number(retryAfter);
  if (!/^\d+$/.test(retryAfter) || !Number.isSafeInteger(seconds)) return null;
  const unit = seconds < 60 ? 'second' : 'minute';
  const wait = seconds < 60 ? seconds : Math.ceil(seconds / 60);
  return { wait, formatParams: { wait: { style: 'unit', unit, unitDisplay: 'long' } } };
}

/** 描述登录失败，只有 401 与 429 会采用服务端已本地化的消息。 */
function describeLogin(response: ErrorResponse): ApiErrorDescription | null {
  if (response.status === 429) {
    const params = waitParams(response);
    if (params) return { key: 'auth.tooManyAttempts', params };
  }
  if (response.status === 401 || response.status === 429) {
    const message = serverMessage(response);
    if (message) return { key: SERVER_MESSAGE_KEY, params: { message } };
  }
  return null;
}

/** 按操作与响应状态码把 API 错误映射为要展示的 i18n 键与插值参数。 */
export function describeApiError(operation: ApiOperation, error: unknown): ApiErrorDescription {
  if (isNetworkFailure(error)) return { key: 'errors.networkError' };
  const response = responseOf(error);
  const status = response?.status;
  if (response && operation === 'login') {
    const login = describeLogin(response);
    if (login) return login;
  }
  if (operation === 'updateBinding' && status === 404 && response && serverMessage(response) === PLATFORM_NOT_FOUND_MESSAGE) {
    return { key: 'errors.platformNotFound' };
  }
  const specific = status === undefined ? undefined : STATUS_KEYS[operation]?.[status];
  return { key: specific ?? FALLBACK_KEYS[operation] };
}
