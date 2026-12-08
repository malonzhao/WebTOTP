/** 个人资料接口返回的当前用户。 */
export interface User {
  id: string;
  username: string;
  isActive: boolean;
  hasSecondaryPassword: boolean;
  createdAt: string;
  updatedAt: string;
}

/** 平台接口返回的平台。 */
export interface Platform {
  id: string;
  name: string;
  createdAt: string;
  updatedAt: string;
}

/** 绑定接口返回的用户与平台账户绑定。 */
export interface UserPlatform {
  id: string;
  userId: string;
  platformId: string;
  accountName: string;
  createdAt: string;
  updatedAt: string;
}

/** 带所属平台的绑定。 */
export interface UserPlatformWithPlatform extends UserPlatform {
  platform: Platform;
}

/** 访问令牌与刷新令牌对。 */
export interface AuthTokens {
  accessToken: string;
  refreshToken: string;
}
