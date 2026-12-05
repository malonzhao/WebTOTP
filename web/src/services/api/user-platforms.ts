import { apiBaseURL, apiClient } from './client';
import { reportError } from '../../utils/report-error';
import { UserPlatformWithPlatform } from '../../types';

export interface CreateUserPlatformDto {
  platformId: string;
  accountName: string;
  secret: string;
}

/** 修改绑定的请求体，只包含要变更的字段。 */
export interface UpdateUserPlatformDto {
  platformId?: string;
  accountName?: string;
}

export interface OTPResponse {
  token: string;
  expiresIn: number;
  serverTime: number;
  expiresAt: number;
}

/** 批量验证码响应中无法给出验证码的绑定及原因。 */
export interface UnavailableCode {
  id: string;
  reason: 'not_found' | 'undecryptable';
}

/** 批量验证码响应，items 与 unavailable 均按请求顺序排列。 */
export interface BatchOTPResponse {
  items: { id: string; token: string }[];
  unavailable: UnavailableCode[];
  serverTime: number;
  expiresAt: number;
}

export class UserPlatformsService {
  async findAll(page: number = 1, limit: number = 20, search: string = ''): Promise<{ data: UserPlatformWithPlatform[]; total: number; hasMore: boolean }> {
    return apiClient.get(`/user-platforms?page=${page}&limit=${limit}&search=${encodeURIComponent(search)}`);
  }

  async create(createUserPlatformDto: CreateUserPlatformDto): Promise<UserPlatformWithPlatform> {
    return apiClient.post('/user-platforms', createUserPlatformDto);
  }

  async update(id: string, updateUserPlatformDto: UpdateUserPlatformDto): Promise<UserPlatformWithPlatform> {
    return apiClient.patch(`/user-platforms/${id}`, updateUserPlatformDto);
  }

  async delete(id: string): Promise<void> {
    return apiClient.delete(`/user-platforms/${id}`);
  }

  /** 用页面卸载后仍可完成的 keepalive 请求删除绑定，不做 401 刷新，网络错误与 404 以外的失败状态只记录不抛出。 */
  deleteKeepalive(id: string): Promise<void> {
    const accessToken = localStorage.getItem('accessToken');
    if (!accessToken) return Promise.resolve();
    return fetch(`${apiBaseURL}/user-platforms/${id}`, {
      method: 'DELETE',
      keepalive: true,
      headers: { Authorization: `Bearer ${accessToken}` },
    }).then(
      response => {
        if (response.ok || response.status === 404) return;
        reportError(
          `Failed to send a deferred binding deletion for ${id}: HTTP ${response.status}`,
          new Error(`Deferred binding deletion returned HTTP ${response.status}`),
        );
      },
      error => reportError(`Failed to send a deferred binding deletion for ${id}`, error),
    );
  }

  async generateBatchOTP(ids: string[]): Promise<BatchOTPResponse> {
    return apiClient.post('/user-platforms/otp/batch', { ids });
  }
}

export const userPlatformsService = new UserPlatformsService();
