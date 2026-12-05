/** 用户主动登出时在清除令牌之前同步调用的回调。 */
let beforeLogout: (() => void) | null = null;

/** 注册用户主动登出前同步调用的回调，替换已注册的回调。 */
export function setBeforeLogout(hook: (() => void) | null): void {
  beforeLogout = hook;
}

/** 调用已注册的登出前回调。 */
export function runBeforeLogout(): void {
  beforeLogout?.();
}
