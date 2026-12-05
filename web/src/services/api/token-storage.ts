import type { AuthTokens } from '../../types';

/** localStorage 中每次写入或清除令牌后更新的代数键，其他标签页据此同步会话。 */
export const AUTH_GENERATION_KEY = 'authGeneration';

/** 写入一个唯一的新令牌代数，使并发写入的标签页也总能产生值变化。 */
const bumpGeneration = (): void => {
  localStorage.setItem(AUTH_GENERATION_KEY, `${Date.now()}-${Math.random().toString(36).slice(2)}`);
};

/** 解析 access token 的 JWT payload 中的 sub，无法解析时返回 null。 */
export function tokenSubject(accessToken: string): string | null {
  try {
    const payload = accessToken.split('.')[1];
    if (!payload) {
      return null;
    }
    const base64 = payload.replace(/-/g, '+').replace(/_/g, '/').padEnd(Math.ceil(payload.length / 4) * 4, '=');
    const { sub } = JSON.parse(atob(base64)) as { sub?: unknown };
    return typeof sub === 'string' ? sub : null;
  } catch {
    return null;
  }
}

/** 读取已存储的完整令牌对，缺任一项时返回 null。 */
export function readStoredTokens(): AuthTokens | null {
  const accessToken = localStorage.getItem('accessToken');
  const refreshToken = localStorage.getItem('refreshToken');
  if (!accessToken || !refreshToken) {
    return null;
  }
  return { accessToken, refreshToken };
}

/** 存储令牌对并更新代数。 */
export function writeStoredTokens(tokens: AuthTokens): void {
  localStorage.setItem('accessToken', tokens.accessToken);
  localStorage.setItem('refreshToken', tokens.refreshToken);
  bumpGeneration();
}

/** 清除令牌对并更新代数。 */
export function clearStoredTokens(): void {
  localStorage.removeItem('accessToken');
  localStorage.removeItem('refreshToken');
  bumpGeneration();
}

/** 会话结束的原因。 */
export type SessionEndReason = 'expired' | 'signedOut';

/** localStorage 中记录最近一次会话结束原因的键。 */
export const END_REASON_KEY = 'authEndReason';

/** 读取已存储的会话结束原因，没有或无法识别时返回 null。 */
export function readEndReason(): SessionEndReason | null {
  const reason = localStorage.getItem(END_REASON_KEY);
  return reason === 'expired' || reason === 'signedOut' ? reason : null;
}

/** 记录会话结束原因并清除令牌，返回最终记录的原因。 */
export function endStoredSession(reason: SessionEndReason): SessionEndReason {
  const recorded = reason === 'expired' && !readStoredTokens() ? readEndReason() ?? reason : reason;
  localStorage.setItem(END_REASON_KEY, recorded);
  clearStoredTokens();
  return recorded;
}

/** 清除已存储的会话结束原因。 */
export function clearEndReason(): void {
  localStorage.removeItem(END_REASON_KEY);
}
