import { create } from 'zustand';

/** localStorage 中每次遮罩全部卡片并广播时更新的代数键，其他标签页据此一并遮罩。 */
export const PRIVACY_MASK_KEY = 'privacyMaskGeneration';

/** 验证二级密码后免验证显示或复制卡片的窗口毫秒数。 */
export const WINDOW_DURATION_MS = 5 * 60 * 1000;

/** 本地窗口比服务端揭示授权提前结束的毫秒数。 */
export const GRANT_MARGIN_MS = 5 * 1000;

/** 验证二级密码得到的揭示授权，expiresAt 为本地墙钟上窗口结束的时刻。 */
export interface RevealGrant {
  value: string;
  expiresAt: number;
}

/** 已显示卡片的明文，expiresAt 为该验证码所在周期在服务端时钟上的结束时刻，cardDeadline 为本地墙钟上卡片授权到期、卡片自动遮罩的时刻。 */
export interface PlainCard {
  accountName: string;
  token: string;
  expiresAt: number;
  cardGrant: string;
  cardDeadline: number;
}

/** 刷新已显示卡片时可更新的明文字段。 */
export type PlainUpdate = Partial<Pick<PlainCard, 'accountName' | 'token' | 'expiresAt'>>;

/** 遮罩 store 的状态与操作。 */
interface PrivacyState {
  revealed: ReadonlySet<string>;
  grant: RevealGrant | null;
  plain: ReadonlyMap<string, PlainCard>;
  reveal: (id: string, card: PlainCard) => void;
  updatePlain: (id: string, update: PlainUpdate) => void;
  hide: (id: string) => void;
  openWindow: (grant: string) => void;
  endWindow: () => void;
  windowOpen: () => boolean;
  expireDue: () => void;
  maskAll: (options: { broadcast: boolean }) => void;
}

/** 每张明文显示的卡片到期后自动遮罩的计时器。 */
const cardTimers = new Map<string, ReturnType<typeof setTimeout>>();

/** 验证窗口到期后清除授权的计时器。 */
let windowTimer: ReturnType<typeof setTimeout> | null = null;

/** 每次遮罩全部卡片时递增的代数。 */
let generation = 0;

/** 取消指定卡片的自动遮罩计时器。 */
function stopCardTimer(id: string): void {
  const timer = cardTimers.get(id);
  if (timer !== undefined) {
    clearTimeout(timer);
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

/** 返回去掉指定卡片后的显示集合与明文表，都不含时返回 null。 */
function without(
  state: Pick<PrivacyState, 'revealed' | 'plain'>,
  ids: readonly string[],
): Pick<PrivacyState, 'revealed' | 'plain'> | null {
  const present = ids.filter(id => state.revealed.has(id) || state.plain.has(id));
  if (present.length === 0) return null;
  const revealed = new Set(state.revealed);
  const plain = new Map(state.plain);
  for (const id of present) {
    revealed.delete(id);
    plain.delete(id);
  }
  return { revealed, plain };
}

/** 只存在于内存中的按卡片明文显示状态、已显示卡片的明文与验证窗口授权，页面加载时全部遮罩且窗口关闭。 */
export const usePrivacyStore = create<PrivacyState>()((set, get) => ({
  revealed: new Set<string>(),
  grant: null,
  plain: new Map<string, PlainCard>(),

  reveal: (id, card) => {
    stopCardTimer(id);
    cardTimers.set(id, setTimeout(() => {
      cardTimers.delete(id);
      usePrivacyStore.getState().hide(id);
    }, Math.max(0, card.cardDeadline - Date.now())));
    set(state => ({
      revealed: state.revealed.has(id) ? state.revealed : new Set(state.revealed).add(id),
      plain: new Map(state.plain).set(id, card),
    }));
  },

  updatePlain: (id, update) => {
    set(state => {
      const card = state.plain.get(id);
      if (!state.revealed.has(id) || card === undefined) return state;
      if (update.expiresAt !== undefined && update.expiresAt < card.expiresAt) return state;
      return { plain: new Map(state.plain).set(id, { ...card, ...update }) };
    });
  },

  hide: id => {
    stopCardTimer(id);
    set(state => without(state, [id]) ?? state);
  },

  openWindow: value => {
    stopWindowTimer();
    const duration = WINDOW_DURATION_MS - GRANT_MARGIN_MS;
    windowTimer = setTimeout(() => {
      windowTimer = null;
      set({ grant: null });
    }, duration);
    set({ grant: { value, expiresAt: Date.now() + duration } });
  },

  endWindow: () => {
    stopWindowTimer();
    set(state => (state.grant === null ? state : { grant: null }));
  },

  windowOpen: () => {
    const { grant } = get();
    return grant !== null && Date.now() < grant.expiresAt;
  },

  expireDue: () => {
    const now = Date.now();
    const { plain, grant } = get();
    const expired = [...plain].filter(([, card]) => card.cardDeadline <= now).map(([id]) => id);
    expired.forEach(id => stopCardTimer(id));
    const windowExpired = grant !== null && grant.expiresAt <= now;
    if (windowExpired) stopWindowTimer();
    if (expired.length === 0 && !windowExpired) return;
    set(state => {
      const cards = without(state, expired) ?? {};
      return windowExpired ? { ...cards, grant: null } : cards;
    });
  },

  maskAll: ({ broadcast }) => {
    generation += 1;
    for (const timer of cardTimers.values()) clearTimeout(timer);
    cardTimers.clear();
    stopWindowTimer();
    set(state =>
      state.revealed.size === 0 && state.plain.size === 0 && state.grant === null
        ? state
        : { revealed: new Set<string>(), plain: new Map<string, PlainCard>(), grant: null },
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

/** 当前的遮罩代数，每次遮罩全部卡片后改变。 */
export function maskGeneration(): number {
  return generation;
}
