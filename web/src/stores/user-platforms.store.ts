import { create } from 'zustand';
import { UserPlatformWithPlatform } from '../types';
import { userPlatformsService, CreateUserPlatformDto, UpdateUserPlatformDto, BatchOTPResponse } from '../services/api/user-platforms';
import { describeApiError, type ApiOperation } from '../services/api/errors';
import { monotonicNow, wallNow } from '../utils/clock';
import { otpRemainingMs, otpRemainingSeconds, type OTPEntry } from '../utils/otp-display';
import i18n from '../i18n';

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
  loadUserPlatforms: (page?: number, limit?: number, search?: string) => Promise<void>;
  loadMoreUserPlatforms: (limit?: number) => Promise<void>;
  createUserPlatform: (data: CreateUserPlatformDto) => Promise<UserPlatformWithPlatform>;
  updateUserPlatform: (id: string, patch: UpdateUserPlatformDto) => Promise<UserPlatformWithPlatform>;
  deleteUserPlatform: (id: string) => Promise<void>;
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
      token: item.token,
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

    loadUserPlatforms: async (page = 1, limit = 20, search = get().search) => {
      const request = ++listRequest;
      const session = generation;
      set({ isLoading: true, isLoadingMore: false, search });
      try {
        const { data, total, hasMore } = await userPlatformsService.findAll(page, limit, search);
        if (request !== listRequest || session !== generation) return;
        set({
          userPlatforms: data,
          total,
          currentPage: page,
          isLoading: false,
          hasMore,
          nextPage: hasMore ? page + 1 : null,
          listError: null,
          loadMoreError: null,
          undecryptable: new Set(),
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

      const page = state.nextPage;
      const request = listRequest;
      const session = generation;
      set({ isLoadingMore: true });
      try {
        const { data, total, hasMore } = await userPlatformsService.findAll(page, limit, state.search);
        if (request !== listRequest || session !== generation) return;
        set(currentState => {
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
          userPlatforms: state.userPlatforms.map(item => (item.id === id ? updated : item)),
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

    deleteUserPlatform: async (id) => {
      await userPlatformsService.delete(id);
      await get().loadUserPlatforms();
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
      });
    },
    reloadUserPlatforms: async () => {
      const { search } = get();
      get().resetUserPlatforms();
      await get().loadUserPlatforms(1, 20, search);
    },
  };
});
