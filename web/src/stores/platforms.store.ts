import { create } from 'zustand';
import { Platform } from '../types';
import { platformsService, CreatePlatformDto, UpdatePlatformDto } from '../services/api/platforms';
import { describeApiError } from '../services/api/errors';
import i18n from '../i18n';

/** 平台列表每页请求的条数，等于 API 允许的最大值。 */
export const PLATFORM_PAGE_SIZE = 100;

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
      const { key, params } = describeApiError('loadPlatforms', error);
      set({
        loadError: i18n.t(key, params),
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
