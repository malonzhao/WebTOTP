import { create } from 'zustand';

/** localStorage 中每次遮罩全部卡片并广播时更新的代数键，其他标签页据此一并遮罩。 */
export const PRIVACY_MASK_KEY = 'privacyMaskGeneration';

/** 单张卡片明文显示的毫秒数。 */
export const REVEAL_DURATION_MS = 5 * 60 * 1000;

/** 验证二级密码后免验证显示卡片的窗口毫秒数。 */
export const WINDOW_DURATION_MS = 5 * 60 * 1000;

/** 遮罩 store 的状态与操作。 */
interface PrivacyState {
  revealed: ReadonlySet<string>;
  windowEndsAt: number | null;
  reveal: (id: string) => void;
  hide: (id: string) => void;
  openWindow: () => void;
  windowOpen: () => boolean;
  expireDue: () => void;
  maskAll: (options: { broadcast: boolean }) => void;
}

/** 每张明文显示的卡片的到期时刻与到期后自动遮罩的计时器。 */
const cardTimers = new Map<string, { endsAt: number; timer: ReturnType<typeof setTimeout> }>();

/** 验证窗口到期后关闭窗口的计时器。 */
let windowTimer: ReturnType<typeof setTimeout> | null = null;

/** 取消指定卡片的明文显示计时器并清除其到期时刻。 */
function stopCardTimer(id: string): void {
  const card = cardTimers.get(id);
  if (card !== undefined) {
    clearTimeout(card.timer);
    cardTimers.delete(id);
  }
}

/** 取消验证窗口计时器。 */
function stopWindowTimer(): void {
  if (windowTimer !== null) {
    clearTimeout(windowTimer);
    windowTimer = null;
  }
}

/** 只存在于内存中的按卡片明文显示状态与验证窗口，页面加载时全部遮罩且窗口关闭。 */
export const usePrivacyStore = create<PrivacyState>()((set, get) => ({
  revealed: new Set<string>(),
  windowEndsAt: null,

  reveal: id => {
    stopCardTimer(id);
    const timer = setTimeout(() => {
      cardTimers.delete(id);
      usePrivacyStore.getState().hide(id);
    }, REVEAL_DURATION_MS);
    cardTimers.set(id, { endsAt: Date.now() + REVEAL_DURATION_MS, timer });
    set(state => (state.revealed.has(id) ? state : { revealed: new Set(state.revealed).add(id) }));
  },

  hide: id => {
    stopCardTimer(id);
    set(state => {
      if (!state.revealed.has(id)) return state;
      const revealed = new Set(state.revealed);
      revealed.delete(id);
      return { revealed };
    });
  },

  openWindow: () => {
    stopWindowTimer();
    windowTimer = setTimeout(() => {
      windowTimer = null;
      set({ windowEndsAt: null });
    }, WINDOW_DURATION_MS);
    set({ windowEndsAt: Date.now() + WINDOW_DURATION_MS });
  },

  windowOpen: () => {
    const { windowEndsAt } = get();
    return windowEndsAt !== null && Date.now() < windowEndsAt;
  },

  expireDue: () => {
    const now = Date.now();
    const expired = [...cardTimers].filter(([, card]) => card.endsAt <= now).map(([id]) => id);
    expired.forEach(id => stopCardTimer(id));
    const { windowEndsAt } = get();
    const windowExpired = windowEndsAt !== null && windowEndsAt <= now;
    if (windowExpired) stopWindowTimer();
    if (expired.length === 0 && !windowExpired) return;
    set(state => {
      const revealed = new Set(state.revealed);
      expired.forEach(id => revealed.delete(id));
      return windowExpired ? { revealed, windowEndsAt: null } : { revealed };
    });
  },

  maskAll: ({ broadcast }) => {
    for (const card of cardTimers.values()) clearTimeout(card.timer);
    cardTimers.clear();
    stopWindowTimer();
    set(state =>
      state.revealed.size === 0 && state.windowEndsAt === null
        ? state
        : { revealed: new Set<string>(), windowEndsAt: null },
    );
    if (broadcast) {
      localStorage.setItem(PRIVACY_MASK_KEY, `${Date.now()}-${Math.random().toString(36).slice(2)}`);
    }
  },
}));

/** 判断指定绑定的卡片当前是否明文显示。 */
export function isRevealed(id: string): boolean {
  return usePrivacyStore.getState().revealed.has(id);
}
