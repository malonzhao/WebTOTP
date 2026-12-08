import { apiClient } from './client';
import type { AuthTokens, User } from '../../types';
import type { LoginDto } from './dto/auth.dto';
import { clearStoredTokens, readStoredTokens, writeStoredTokens } from './token-storage';

export interface UpdatePasswordDto {
  currentPassword: string;
  newPassword: string;
  confirmPassword: string;
}

export interface UpdateUsernameDto {
  username: string;
}

/** 设置或修改二级密码时恰好一个的校验字段：登录密码或当前二级密码。 */
export type SecondaryPasswordCheck =
  | { currentPassword: string; currentSecondaryPassword?: never }
  | { currentSecondaryPassword: string; currentPassword?: never };

/** 设置或修改二级密码的请求体。 */
export type SetSecondaryPasswordDto = SecondaryPasswordCheck & {
  newSecondaryPassword: string;
  confirmSecondaryPassword: string;
};

/** 清除二级密码的请求体。 */
export interface ClearSecondaryPasswordDto {
  currentPassword: string;
}

/** 验证二级密码的请求体。 */
export interface VerifySecondaryPasswordDto {
  secondaryPassword: string;
}

/** 验证二级密码成功的响应体，revealGrantExpiresAt 为 Unix 毫秒。 */
export interface VerifySecondaryPasswordResponse {
  revealGrant: string;
  revealGrantExpiresAt: number;
}

/** 只含提示消息的响应体。 */
export interface MessageResponse {
  message: string;
}

export interface UpdatePasswordResponse extends AuthTokens, MessageResponse {}

export class AuthService {
  async login(loginDto: LoginDto): Promise<AuthTokens> {
    return apiClient.post<AuthTokens>('/auth/login', loginDto);
  }

  async logout(refreshToken: string, timeout?: number): Promise<void> {
    return apiClient.post<void>('/auth/logout', { refreshToken }, { timeout });
  }

  async getCurrentUser(): Promise<User> {
    return apiClient.get<User>('/users/profile');
  }

  async updatePassword(updatePasswordDto: UpdatePasswordDto): Promise<UpdatePasswordResponse> {
    return apiClient.patch<UpdatePasswordResponse>('/users/password', updatePasswordDto);
  }

  async updateUsername(updateUsernameDto: UpdateUsernameDto): Promise<MessageResponse> {
    return apiClient.patch<MessageResponse>('/users/username', updateUsernameDto);
  }

  async setSecondaryPassword(setSecondaryPasswordDto: SetSecondaryPasswordDto): Promise<MessageResponse> {
    return apiClient.put<MessageResponse>('/users/secondary-password', setSecondaryPasswordDto);
  }

  async clearSecondaryPassword(clearSecondaryPasswordDto: ClearSecondaryPasswordDto): Promise<void> {
    return apiClient.delete<void>('/users/secondary-password', { data: clearSecondaryPasswordDto });
  }

  async verifySecondaryPassword(verifySecondaryPasswordDto: VerifySecondaryPasswordDto): Promise<VerifySecondaryPasswordResponse> {
    return apiClient.post<VerifySecondaryPasswordResponse>('/users/secondary-password/verify', verifySecondaryPasswordDto);
  }

  static setTokens(tokens: AuthTokens): void {
    writeStoredTokens(tokens);
  }

  static getTokens(): AuthTokens | null {
    return readStoredTokens();
  }

  static clearTokens(): void {
    clearStoredTokens();
  }
}

export const authService = new AuthService();
