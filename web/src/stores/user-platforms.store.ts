import { create } from 'zustand';
import { UserPlatformWithPlatform } from '../types';
import { userPlatformsService, CreateUserPlatformDto, UpdateUserPlatformDto, BatchOTPResponse } from '../services/api/user-platforms';
import { describeApiError, type ApiOperation } from '../services/api/errors';
import { monotonicNow, wallNow } from '../utils/clock';
import { otpRemainingMs, otpRemainingSeconds, type OTPEntry } from '../utils/otp-display';
import i18n from '../i18n';
import { setBeforeLogout } from './logout-hook';
import { usePrivacyStore } from './privacy.store';

/** 单次批量验证码请求最多包含的绑定数。 */
const BATCH_SIZE = 200;

/** 验证码请求失败后自动重试前的等待时长（毫秒）。 */
const FAILURE_BACKOFF_MS = 5000;

/** 响应到达时验证码已过期的情况下，下一次自动请求前的等待时长（毫秒）。 */
const EXPIRED_RESPONSE_BACKOFF_MS = 1000;

export { otpRemainingMs, otpRemainingSeconds };

/** 按操作把 API 错误翻译为当前界面语言的提示。 */
const apiErrorText = (operation: ApiOperation, error: unknown): string => {
  const { key, params } = describeApiError(operation, error);
  return i18n.t(key, params);
};

/** refreshOTPs 的选项，force 为 true 时忽略失败后的退避。 */
export interface RefreshOptions {
  force?: boolean;
}

/** 已从列表隐藏、等待撤销窗口结束后才发送删除的绑定及其原位置，index 为 -1 表示安排时它不在列表中。 */
export interface PendingDeletion {
  item: UserPlatformWithPlatform;
  index: number;
}

/** 一次删除恢复时所需的上下文：原位置、移除时的搜索词，以及它是否曾被列表响应滤掉。 */
interface RemovalTarget {
  item: UserPlatformWithPlatform;
  index: number;
  search: string;
  filtered: boolean;
}

/** 延迟删除失败后的提示文案与被放回列表的绑定。 */
export interface DeleteError {
  message: string;
  item: UserPlatformWithPlatform;
}

/** 判断删除错误是否表示绑定已不存在。 */
const isAlreadyDeleted = (error: unknown): boolean =>
  describeApiError('deleteBinding', error).key === 'errors.bindingNotFound';

/** 把绑定放回列表的指定位置并恢复总数，已在列表中时不变。 */
function restoreItem(
  state: UserPlatformsState,
  item: UserPlatformWithPlatform,
  index: number,
): Partial<UserPlatformsState> {
  if (state.userPlatforms.some(current => current.id === item.id)) return {};
  const userPlatforms = [...state.userPlatforms];
  userPlatforms.splice(Math.min(index, userPlatforms.length), 0, item);
  return { userPlatforms, total: state.total + 1 };
}

/** 从列表响应中去掉待删除与本会话已删除的绑定，并按实际去掉的数量扣减总数。 */
function withoutPending(
  state: UserPlatformsState,
  data: UserPlatformWithPlatform[],
  total: number,
  deletedIds: ReadonlySet<string>,
): { data: UserPlatformWithPlatform[]; total: number } {
  const pendingId = state.pendingDeletion?.item.id;
  if (pendingId === undefined && !deletedIds.size) return { data, total };
  const visible = data.filter(item => item.id !== pendingId && !deletedIds.has(item.id));
  return { data: visible, total: Math.max(0, total - (data.length - visible.length)) };
}

interface UserPlatformsState {
  userPlatforms: UserPlatformWithPlatform[];
  total: number;
  search: string;
  currentPage: number;
  isLoading: boolean;
  isLoadingMore: boolean;
  listError: string | null;
  loadMoreError: string | null;
  codesError: string | null;
  otpData: Map<string, OTPEntry>;
  undecryptable: Set<string>;
  refreshingPlatforms: Set<string>;
  hasMore: boolean;
  nextPage: number | null;
  pendingDeletion: PendingDeletion | null;
  deleteError: DeleteError | null;
  loadUserPlatforms: (page?: number, limit?: number, search?: string) => Promise<void>;
  loadMoreUserPlatforms: (limit?: number) => Promise<void>;
  createUserPlatform: (data: CreateUserPlatformDto) => Promise<UserPlatformWithPlatform>;
  updateUserPlatform: (id: string, patch: UpdateUserPlatformDto) => Promise<UserPlatformWithPlatform>;
  scheduleDeletion: (item: UserPlatformWithPlatform) => void;
  undoDeletion: () => void;
  commitDeletion: () => Promise<void>;
  settleDeletion: () => Promise<void>;
  retryDeletion: () => Promise<void>;
  dismissDeleteError: () => void;
  sendPendingDeletionKeepalive: () => void;
  refreshOTPs: (ids: string[], options?: RefreshOptions) => Promise<void>;
  dismissLoadMoreError: () => void;
  clearOTPData: (id: string) => void;
  resetUserPlatforms: () => void;
  reloadUserPlatforms: () => Promise<void>;
}

/** 把一批验证码响应合入绑定状态。 */
function applyBatch(
  state: UserPlatformsState,
  response: BatchOTPResponse,
  localExpiresAt: number,
  wallExpiresAt: number,
): Partial<UserPlatformsState> {
  const otpData = new Map(state.otpData);
  const undecryptable = new Set(state.undecryptable);
  const currentIds = new Set(state.userPlatforms.map(item => item.id));
  const removed = new Set<string>();
  for (const item of response.items) {
    if (!currentIds.has(item.id)) continue;
    otpData.set(item.id, {
      expiresIn: Math.ceil((response.expiresAt - response.serverTime) / 1000),
      serverTime: response.serverTime,
      expiresAt: response.expiresAt,
      localExpiresAt,
      wallExpiresAt,
    });
  }
  for (const { id, reason } of response.unavailable ?? []) {
    if (!currentIds.has(id)) continue;
    otpData.delete(id);
    if (reason === 'not_found') removed.add(id);
    else undecryptable.add(id);
  }
  if (!removed.size) return { otpData, undecryptable };
  return {
    otpData,
    undecryptable,
    userPlatforms: state.userPlatforms.filter(item => !removed.has(item.id)),
    total: Math.max(0, state.total - removed.size),
  };
}

export const useUserPlatformsStore = create<UserPlatformsState>((set, get) => {
  let activeRefresh: Promise<void> | null = null;
  let generation = 0;
  let retryAt = -Infinity;
  let listRequest = 0;
  const inflightDeletions = new Set<Promise<void>>();
  /** 本会话中服务端已删除（含 404）的绑定 id。 */
  const deletedIds = new Set<string>();
  /** 自上次整表加载以来列表响应返回过的绑定 id，即已加载的服务端范围。 */
  let loadedIds = new Set<string>();
  /** 已加载范围内自上次整表加载或加载更多以来被服务端删除、尚未计入分页偏移的行数。 */
  let removedSinceLoad = 0;
  /** 待删除绑定安排时的搜索词。 */
  let pendingSearch = '';
  /** 待删除绑定是否曾被列表响应滤掉。 */
  let pendingFiltered = false;

  /** 记录列表响应中出现的待删除绑定，供撤销时判断是否需要重新加载。 */
  const notePendingIn = (data: UserPlatformWithPlatform[]) => {
    const pendingId = get().pendingDeletion?.item.id;
    if (pendingId !== undefined && data.some(item => item.id === pendingId)) pendingFiltered = true;
  };

  /** 撤销或删除失败时恢复绑定：同一搜索且曾移除时放回原位，搜索已变或曾被列表响应滤掉时重新加载当前搜索。 */
  const restore = (target: RemovalTarget, extra: Partial<UserPlatformsState>) => {
    const sameSearch = get().search === target.search;
    if (target.index !== -1 && sameSearch) {
      set(state => ({ ...restoreItem(state, target.item, target.index), ...extra }));
      return;
    }
    set(extra);
    if (!sameSearch || target.filtered) void get().loadUserPlatforms();
  };

  /** 发送删除请求：成功或 404 时记为已删除、清掉其验证码并从列表移除，其他失败时恢复并记录错误，会话已重置则忽略结果。 */
  const sendDeletion = async (target: RemovalTarget): Promise<void> => {
    const { item } = target;
    const session = generation;
    try {
      await userPlatformsService.delete(item.id);
    } catch (error) {
      if (session !== generation) return;
      if (!isAlreadyDeleted(error)) {
        restore(target, { deleteError: { message: apiErrorText('deleteBinding', error), item } });
        return;
      }
    }
    if (session !== generation) return;
    if (!deletedIds.has(item.id)) {
      deletedIds.add(item.id);
      if (loadedIds.has(item.id)) removedSinceLoad += 1;
    }
    get().clearOTPData(item.id);
    set(state => {
      if (!state.userPlatforms.some(current => current.id === item.id)) return {};
      return {
        userPlatforms: state.userPlatforms.filter(current => current.id !== item.id),
        total: Math.max(0, state.total - 1),
      };
    });
  };

  /** 记录一次进行中的删除，结束后移除记录。 */
  const trackDeletion = (request: Promise<void>): Promise<void> => {
    inflightDeletions.add(request);
    void request.finally(() => inflightDeletions.delete(request));
    return request;
  };

  return {
    userPlatforms: [],
    total: 0,
    search: '',
    currentPage: 1,
    isLoading: false,
    isLoadingMore: false,
    listError: null,
    loadMoreError: null,
    codesError: null,
    otpData: new Map(),
    undecryptable: new Set(),
    refreshingPlatforms: new Set(),
    hasMore: false,
    nextPage: null,
    pendingDeletion: null,
    deleteError: null,

    loadUserPlatforms: async (page = 1, limit = 20, search = get().search) => {
      const request = ++listRequest;
      const session = generation;
      set({ isLoading: true, isLoadingMore: false, search });
      try {
        const response = await userPlatformsService.findAll(page, limit, search);
        if (request !== listRequest || session !== generation) return;
        notePendingIn(response.data);
        loadedIds = new Set(response.data.map(item => item.id));
        removedSinceLoad = response.data.filter(item => deletedIds.has(item.id)).length;
        set(currentState => {
          const { data, total } = withoutPending(currentState, response.data, response.total, deletedIds);
          return {
            userPlatforms: data,
            total,
            currentPage: page,
            isLoading: false,
            hasMore: response.hasMore,
            nextPage: response.hasMore ? page + 1 : null,
            listError: null,
            loadMoreError: null,
            undecryptable: new Set(),
          };
        });
      } catch (error) {
        if (request !== listRequest || session !== generation) return;
        set({
          listError: apiErrorText('loadBindings', error),
          isLoading: false,
          hasMore: false,
          nextPage: null,
        });
      }
    },

    loadMoreUserPlatforms: async (limit = 20) => {
      const state = get();
      if (state.isLoading || state.isLoadingMore || !state.hasMore || state.nextPage === null) return;

      const removed = removedSinceLoad;
      const page = Math.floor(Math.max(0, (state.nextPage - 1) * limit - removed) / limit) + 1;
      const request = listRequest;
      const session = generation;
      set({ isLoadingMore: true });
      try {
        const { hasMore, ...response } = await userPlatformsService.findAll(page, limit, state.search);
        if (request !== listRequest || session !== generation) return;
        notePendingIn(response.data);
        const fresh = response.data.filter(item => !loadedIds.has(item.id));
        removedSinceLoad += fresh.filter(item => deletedIds.has(item.id)).length - removed;
        for (const item of fresh) loadedIds.add(item.id);
        set(currentState => {
          const { data, total } = withoutPending(currentState, response.data, response.total, deletedIds);
          const seen = new Set(currentState.userPlatforms.map(item => item.id));
          return {
            userPlatforms: [...currentState.userPlatforms, ...data.filter(item => !seen.has(item.id))],
            total,
            currentPage: page,
            isLoadingMore: false,
            hasMore,
            nextPage: hasMore ? page + 1 : null,
            loadMoreError: null,
          };
        });
      } catch (error) {
        if (request !== listRequest || session !== generation) return;
        set({
          loadMoreError: apiErrorText('loadMoreBindings', error),
          isLoadingMore: false,
        });
      }
    },

    createUserPlatform: async (data) => {
      const created = await userPlatformsService.create(data);
      await get().loadUserPlatforms();
      return created;
    },

    updateUserPlatform: async (id, patch) => {
      try {
        const updated = await userPlatformsService.update(id, patch);
        set(state => ({
          userPlatforms: state.userPlatforms.map(item => (item.id === id ? { ...item, ...updated } : item)),
        }));
        return updated;
      } catch (error) {
        if (describeApiError('updateBinding', error).key === 'errors.bindingNotFound') {
          set(state => {
            if (!state.userPlatforms.some(item => item.id === id)) return {};
            const otpData = new Map(state.otpData);
            otpData.delete(id);
            return {
              otpData,
              userPlatforms: state.userPlatforms.filter(item => item.id !== id),
              total: Math.max(0, state.total - 1),
            };
          });
        }
        throw error;
      }
    },

    scheduleDeletion: (item) => {
      if (get().pendingDeletion) void get().commitDeletion();
      pendingSearch = get().search;
      pendingFiltered = false;
      set(state => {
        const found = state.userPlatforms.findIndex(current => current.id === item.id);
        return {
          pendingDeletion: { item, index: found },
          userPlatforms: found === -1 ? state.userPlatforms : state.userPlatforms.filter(current => current.id !== item.id),
          total: found === -1 ? state.total : Math.max(0, state.total - 1),
          deleteError: state.deleteError?.item.id === item.id ? null : state.deleteError,
        };
      });
    },

    undoDeletion: () => {
      const pending = get().pendingDeletion;
      if (!pending) return;
      restore({ ...pending, search: pendingSearch, filtered: pendingFiltered }, { pendingDeletion: null });
    },

    commitDeletion: () => {
      const pending = get().pendingDeletion;
      if (!pending) return Promise.resolve();
      set({ pendingDeletion: null });
      usePrivacyStore.getState().hide(pending.item.id);
      return trackDeletion(sendDeletion({ ...pending, search: pendingSearch, filtered: pendingFiltered }));
    },

    settleDeletion: async () => {
      while (inflightDeletions.size) {
        await Promise.allSettled([...inflightDeletions]);
      }
    },

    retryDeletion: () => {
      const failed = get().deleteError;
      if (!failed) return Promise.resolve();
      const { item } = failed;
      let index = -1;
      set(state => {
        const found = state.userPlatforms.findIndex(current => current.id === item.id);
        index = found;
        return {
          deleteError: null,
          userPlatforms: found === -1 ? state.userPlatforms : state.userPlatforms.filter(current => current.id !== item.id),
          total: found === -1 ? state.total : Math.max(0, state.total - 1),
        };
      });
      return trackDeletion(sendDeletion({ item, index, search: get().search, filtered: false }));
    },

    dismissDeleteError: () => set({ deleteError: null }),

    sendPendingDeletionKeepalive: () => {
      const pending = get().pendingDeletion;
      if (!pending) return;
      set({ pendingDeletion: null });
      void userPlatformsService.deleteKeepalive(pending.item.id);
    },

    refreshOTPs: async (ids, options = {}) => {
      const force = options.force === true;
      const currentGeneration = generation;
      if (activeRefresh) {
        await activeRefresh;
        if (generation !== currentGeneration) return;
        return get().refreshOTPs(ids, options);
      }
      if (!force && monotonicNow() < retryAt) return;
      const state = get();
      const loaded = new Set(state.userPlatforms.map(item => item.id));
      const checkedAt = monotonicNow();
      const checkedWall = wallNow();
      const needed = [...new Set(ids)].filter(id => loaded.has(id) && !state.undecryptable.has(id) &&
        otpRemainingMs(state.otpData.get(id), checkedAt, checkedWall) <= 0);
      if (!needed.length) {
        if (state.codesError !== null) set({ codesError: null });
        return;
      }
      set({ refreshingPlatforms: new Set(needed) });
      const request = (async () => {
        try {
          for (let start = 0; start < needed.length; start += BATCH_SIZE) {
            const requestedAt = monotonicNow();
            const response = await userPlatformsService.generateBatchOTP(needed.slice(start, start + BATCH_SIZE));
            const receivedAt = monotonicNow();
            const receivedWall = wallNow();
            if (generation !== currentGeneration) return;
            const validity = (response.expiresAt - response.serverTime) - (receivedAt - requestedAt) / 2;
            set(current => applyBatch(current, response, receivedAt + validity, receivedWall + validity));
          }
          set({ codesError: null });
          const finishedAt = monotonicNow();
          const finishedWall = wallNow();
          const otpData = get().otpData;
          if (needed.some(id => otpData.has(id) && otpRemainingMs(otpData.get(id), finishedAt, finishedWall) <= 0)) {
            retryAt = finishedAt + EXPIRED_RESPONSE_BACKOFF_MS;
          }
        } catch (error) {
          if (generation !== currentGeneration) return;
          retryAt = monotonicNow() + FAILURE_BACKOFF_MS;
          set({ codesError: apiErrorText('generateCodes', error) });
        } finally {
          if (generation === currentGeneration) set({ refreshingPlatforms: new Set() });
        }
      })();
      activeRefresh = request;
      await request;
      if (activeRefresh === request) activeRefresh = null;
    },

    dismissLoadMoreError: () => set({ loadMoreError: null }),
    clearOTPData: (id) => set(state => {
      const otpData = new Map(state.otpData);
      otpData.delete(id);
      return { otpData };
    }),
    resetUserPlatforms: () => {
      generation += 1;
      listRequest += 1;
      activeRefresh = null;
      retryAt = -Infinity;
      deletedIds.clear();
      loadedIds = new Set();
      removedSinceLoad = 0;
      pendingFiltered = false;
      set({
        otpData: new Map(),
        undecryptable: new Set(),
        refreshingPlatforms: new Set(),
        userPlatforms: [],
        total: 0,
        search: '',
        currentPage: 1,
        hasMore: false,
        nextPage: null,
        isLoading: false,
        isLoadingMore: false,
        listError: null,
        loadMoreError: null,
        codesError: null,
        pendingDeletion: null,
        deleteError: null,
      });
    },
    reloadUserPlatforms: async () => {
      const { search } = get();
      get().resetUserPlatforms();
      await get().loadUserPlatforms(1, 20, search);
    },
  };
});

setBeforeLogout(() => useUserPlatformsStore.getState().sendPendingDeletionKeepalive());
