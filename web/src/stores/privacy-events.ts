import { tokenSubject } from '../services/api/token-storage';
import type { AuthTokens } from '../types';
import { useAuthStore } from './auth.store';
import { PRIVACY_MASK_KEY, usePrivacyStore, type RevealGrant } from './privacy.store';

/** 有明文卡片或验证窗口开着时检查到期的间隔毫秒数。 */
export const EXPIRY_CHECK_INTERVAL_MS = 1000;

/** 订阅中关心的会话字段。 */
type Session = { isAuthenticated: boolean; user: { id: string } | null; tokens: AuthTokens | null };

/** 会话令牌所属用户的 id，无法解析时为 null。 */
const subjectOf = (session: Session): string | null =>
  session.tokens ? tokenSubject(session.tokens.accessToken) : null;

/** 判断会话变化是否需要遮罩：会话结束、已知用户被清除或替换，或令牌换成另一个用户。 */
export function sessionEndedOrUserChanged(state: Session, previous: Session): boolean {
  if (previous.isAuthenticated && !state.isAuthenticated) {
    return true;
  }
  if (previous.user !== null && state.user?.id !== previous.user.id) {
    return true;
  }
  const before = subjectOf(previous);
  const after = subjectOf(state);
  return before !== null && after !== null && before !== after;
}

/** 安装遮罩卡片所依据的页面、存储、会话事件与定时到期检查，返回取消订阅函数。 */
export function registerPrivacyEvents(): () => void {
  const maskAll = (broadcast: boolean) => usePrivacyStore.getState().maskAll({ broadcast });
  const receive = (event: Event) => {
    const { key } = event as StorageEvent;
    if (key === PRIVACY_MASK_KEY || key === null) {
      maskAll(false);
    }
  };
  const expireDue = () => usePrivacyStore.getState().expireDue();
  const visibilityChanged = () => {
    if (document.visibilityState === 'visible') {
      expireDue();
      return;
    }
    if (document.visibilityState !== 'hidden') return;
    const privacy = usePrivacyStore.getState();
    if (privacy.revealed.size > 0 || privacy.windowOpen()) {
      maskAll(true);
    }
  };

  let expiryCheck: ReturnType<typeof setInterval> | null = null;
  const stopExpiryCheck = () => {
    if (expiryCheck !== null) {
      clearInterval(expiryCheck);
      expiryCheck = null;
    }
  };
  const updateExpiryCheck = ({ revealed, grant }: { revealed: ReadonlySet<string>; grant: RevealGrant | null }) => {
    if (revealed.size === 0 && grant === null) {
      stopExpiryCheck();
    } else if (expiryCheck === null) {
      expiryCheck = setInterval(expireDue, EXPIRY_CHECK_INTERVAL_MS);
    }
  };

  window.addEventListener('storage', receive);
  window.addEventListener('focus', expireDue);
  document.addEventListener('visibilitychange', visibilityChanged);
  updateExpiryCheck(usePrivacyStore.getState());
  const unsubscribePrivacy = usePrivacyStore.subscribe(updateExpiryCheck);
  const unsubscribe = useAuthStore.subscribe((state: Session, previous: Session) => {
    if (sessionEndedOrUserChanged(state, previous)) {
      maskAll(true);
    }
  });
  return () => {
    window.removeEventListener('storage', receive);
    window.removeEventListener('focus', expireDue);
    document.removeEventListener('visibilitychange', visibilityChanged);
    unsubscribe();
    unsubscribePrivacy();
    stopExpiryCheck();
  };
}
