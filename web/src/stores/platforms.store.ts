import { create } from 'zustand';
import { Platform } from '../types';
import { platformsService, CreatePlatformDto, UpdatePlatformDto } from '../services/api/platforms';
import { apiErrorMessage, errorStatus } from '../utils/api-error';
import i18n from '../i18n';

/** 平台列表每页请求的条数，等于 API 允许的最大值。 */
export const PLATFORM_PAGE_SIZE = 100;

/** 判断删除平台的错误是否因为平台仍被绑定引用。 */
export const isPlatformInUse = (error: unknown): boolean => errorStatus(error) === 409;

interface PlatformsState {
  platforms: Platform[];
  isLoading: boolean;
  loadError: string | null;
  loadPlatforms: () => Promise<void>;
  createPlatform: (data: CreatePlatformDto) => Promise<Platform>;
  updatePlatform: (id: string, data: UpdatePlatformDto) => Promise<void>;
  deletePlatform: (id: string) => Promise<void>;
}

export const usePlatformsStore = create<PlatformsState>((set) => ({
  platforms: [],
  isLoading: false,
  loadError: null,

  loadPlatforms: async () => {
    set({ isLoading: true });
    try {
      const all: Platform[] = [];
      for (let page = 1; ; page += 1) {
        const { platforms, total } = await platformsService.findAll(page, PLATFORM_PAGE_SIZE);
        all.push(...platforms);
        if (!platforms.length || all.length >= total) break;
      }
      set({ platforms: all, isLoading: false, loadError: null });
    } catch (error) {
      set({
        loadError: apiErrorMessage(error, i18n.t('errors.loadPlatformsFailed')),
        isLoading: false,
      });
    }
  },

  createPlatform: async (data) => {
    const created = await platformsService.create(data);
    set(state => ({
      platforms: [created, ...state.platforms.filter(platform => platform.id !== created.id)],
    }));
    return created;
  },

  updatePlatform: async (id, data) => {
    const updated = await platformsService.update(id, data);
    set(state => ({
      platforms: state.platforms.map(platform => (platform.id === id ? updated : platform)),
    }));
  },

  deletePlatform: async (id) => {
    await platformsService.delete(id);
    set(state => ({
      platforms: state.platforms.filter(platform => platform.id !== id),
    }));
  },
}));
