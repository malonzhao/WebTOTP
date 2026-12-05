import { apiClient } from './client';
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

  async generateBatchOTP(ids: string[]): Promise<BatchOTPResponse> {
    return apiClient.post('/user-platforms/otp/batch', { ids });
  }
}

export const userPlatformsService = new UserPlatformsService();
