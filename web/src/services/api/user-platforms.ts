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

/** 批量验证码接口给出的一个绑定的验证码有效窗口，不含验证码本身。 */
export interface OTPWindow {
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
  items: { id: string }[];
  unavailable: UnavailableCode[];
  serverTime: number;
  expiresAt: number;
}

/** 揭示用途，show 用于显示账户名与验证码，copy 用于复制验证码。 */
export type RevealPurpose = 'show' | 'copy';

/** 揭示接口的请求体，grant 为二级密码验证或上一次揭示给出的授权。 */
export interface RevealRequest {
  grant: string;
  purpose: RevealPurpose;
}

/** 揭示接口的响应，含账户名与当前验证码，cardGrant 为该卡片后续揭示用的授权。 */
export interface RevealResponse {
  accountName: string;
  token: string;
  serverTime: number;
  expiresAt: number;
  cardGrant?: string;
  cardGrantExpiresAt?: number;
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

  async reveal(id: string, request: RevealRequest): Promise<RevealResponse> {
    return apiClient.post(`/user-platforms/${id}/reveal`, request);
  }
}

export const userPlatformsService = new UserPlatformsService();
