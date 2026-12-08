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
  | 'generateCodes'
  | 'setSecondaryPasswordWithPassword'
  | 'setSecondaryPasswordWithSecondaryPassword'
  | 'clearSecondaryPassword'
  | 'verifySecondaryPassword';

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
  setSecondaryPasswordWithPassword: 'errors.setSecondaryPasswordFailed',
  setSecondaryPasswordWithSecondaryPassword: 'errors.setSecondaryPasswordFailed',
  clearSecondaryPassword: 'errors.clearSecondaryPasswordFailed',
  verifySecondaryPassword: 'errors.verifySecondaryPasswordFailed',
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
  setSecondaryPasswordWithPassword: {
    400: 'errors.secondaryPasswordRejected',
    403: 'errors.signInPasswordIncorrect',
    429: 'errors.secondaryPasswordThrottledLater',
  },
  setSecondaryPasswordWithSecondaryPassword: {
    400: 'errors.secondaryPasswordRejectedWithSecondary',
    403: 'errors.secondaryPasswordIncorrect',
    429: 'errors.secondaryPasswordThrottledLater',
  },
  clearSecondaryPassword: { 403: 'errors.signInPasswordIncorrect', 429: 'errors.secondaryPasswordThrottledLater' },
  verifySecondaryPassword: {
    403: 'errors.secondaryPasswordIncorrect',
    409: 'errors.secondaryPasswordNotSet',
    429: 'errors.secondaryPasswordThrottledLater',
  },
};

/** 受二级密码尝试次数限制、429 时按 Retry-After 提示等待时长的操作。 */
const SECONDARY_PASSWORD_OPERATIONS: ReadonlySet<ApiOperation> = new Set<ApiOperation>([
  'setSecondaryPasswordWithPassword',
  'setSecondaryPasswordWithSecondaryPassword',
  'clearSecondaryPassword',
  'verifySecondaryPassword',
]);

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

/** 读取响应 Retry-After 中的整数秒，无有效值时返回 null。 */
function parseRetryAfter(response: ErrorResponse): number | null {
  const retryAfter = String(AxiosHeaders.from(response.headers).get('Retry-After') ?? '').trim();
  const seconds = Number(retryAfter);
  return /^\d+$/.test(retryAfter) && Number.isSafeInteger(seconds) ? seconds : null;
}

/** 返回请求错误的 HTTP 状态码，没有响应时返回 undefined。 */
export function errorStatus(error: unknown): number | undefined {
  return isNetworkFailure(error) ? undefined : responseOf(error)?.status;
}

/** 返回 429 请求错误 Retry-After 中的整数秒，其他错误或无有效值时返回 null。 */
export function retryAfterSeconds(error: unknown): number | null {
  const response = responseOf(error);
  return response?.status === 429 ? parseRetryAfter(response) : null;
}

/** 把等待秒数转成等待时长插值参数，不足一分钟按秒，否则按向上取整的分钟。 */
export function waitParams(seconds: number): Record<string, unknown> {
  const unit = seconds < 60 ? 'second' : 'minute';
  const wait = seconds < 60 ? seconds : Math.ceil(seconds / 60);
  return { wait, formatParams: { wait: { style: 'unit', unit, unitDisplay: 'long' } } };
}

/** 描述登录失败，只有 401 与 429 会采用服务端已本地化的消息。 */
function describeLogin(response: ErrorResponse): ApiErrorDescription | null {
  if (response.status === 429) {
    const seconds = parseRetryAfter(response);
    if (seconds !== null) return { key: 'auth.tooManyAttempts', params: waitParams(seconds) };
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
  if (response && status === 429 && SECONDARY_PASSWORD_OPERATIONS.has(operation)) {
    const seconds = parseRetryAfter(response);
    if (seconds !== null) return { key: 'errors.secondaryPasswordThrottled', params: waitParams(seconds) };
  }
  if (operation === 'updateBinding' && status === 404 && response && serverMessage(response) === PLATFORM_NOT_FOUND_MESSAGE) {
    return { key: 'errors.platformNotFound' };
  }
  const specific = status === undefined ? undefined : STATUS_KEYS[operation]?.[status];
  return { key: specific ?? FALLBACK_KEYS[operation] };
}
