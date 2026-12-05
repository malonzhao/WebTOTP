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
