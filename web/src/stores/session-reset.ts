import { useAuthStore } from './auth.store';
import { useUserPlatformsStore } from './user-platforms.store';

/** 订阅中关心的会话字段。 */
type Session = { isAuthenticated: boolean; user: { id: string } | null };

/** 判断会话变化是否需要清空账户列表：会话结束，或前后都已知的用户 id 不同。 */
export function sessionChangedUser(state: Session, previous: Session): boolean {
  if (previous.isAuthenticated && !state.isAuthenticated) {
    return true;
  }
  const before = previous.user?.id ?? null;
  const after = state.user?.id ?? null;
  return before !== null && after !== null && before !== after;
}

/** 会话结束时清空账户列表与验证码，换用户时清空后重新加载第一页，返回取消订阅函数。 */
export function registerSessionReset(): () => void {
  return useAuthStore.subscribe((state: Session, previous: Session) => {
    if (!sessionChangedUser(state, previous)) {
      return;
    }
    if (state.isAuthenticated) {
      void useUserPlatformsStore.getState().reloadUserPlatforms();
    } else {
      useUserPlatformsStore.getState().resetUserPlatforms();
    }
  });
}
