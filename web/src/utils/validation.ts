/** 校验失败时每个字段对应的 i18n 键。 */
export type FieldErrors<K extends string> = Partial<Record<K, string>>;

/** 登录校验：只要求用户名与密码非空。 */
export function validateLogin(data: { username: string; password: string }): FieldErrors<'username' | 'password'> {
  const errors: FieldErrors<'username' | 'password'> = {};
  if (!data.username) {
    errors.username = 'auth.usernameRequired';
  }
  if (!data.password) {
    errors.password = 'auth.passwordRequired';
  }
  return errors;
}

/** 修改密码校验：新密码须满足长度与字符类别规则、与确认值一致且不同于当前密码。 */
export function validatePasswordChange(data: {
  currentPassword: string;
  newPassword: string;
  confirmPassword: string;
}): FieldErrors<'currentPassword' | 'newPassword' | 'confirmPassword'> {
  const errors: FieldErrors<'currentPassword' | 'newPassword' | 'confirmPassword'> = {};
  if (!data.currentPassword) {
    errors.currentPassword = 'auth.currentPasswordRequired';
  }
  if (!data.newPassword) {
    errors.newPassword = 'auth.newPasswordRequired';
  } else if (data.newPassword.length < 8) {
    errors.newPassword = 'auth.passwordMinLength';
  } else if (!/[a-z]/.test(data.newPassword) || !/[A-Z]/.test(data.newPassword)
    || !/\d/.test(data.newPassword) || !/[^A-Za-z0-9]/.test(data.newPassword)) {
    errors.newPassword = 'auth.passwordStrength';
  } else if (data.newPassword === data.currentPassword) {
    errors.newPassword = 'auth.newPasswordSameAsCurrent';
  }
  if (!data.confirmPassword) {
    errors.confirmPassword = 'auth.confirmPasswordRequired';
  } else if (data.newPassword !== data.confirmPassword) {
    errors.confirmPassword = 'auth.passwordsDoNotMatch';
  }
  return errors;
}
