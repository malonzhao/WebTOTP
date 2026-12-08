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

/** 修改二级密码时用来校验身份的方式：当前二级密码或登录密码。 */
export type SecondaryPasswordCheckMethod = 'secondary' | 'password';

/** 二级密码设置表单的字段。 */
export type SecondaryPasswordField =
  | 'currentPassword'
  | 'currentSecondaryPassword'
  | 'newSecondaryPassword'
  | 'confirmSecondaryPassword';

/** 二级密码至少包含的字符数，按 Unicode 码点计。 */
export const SECONDARY_PASSWORD_MIN_CHARS = 6;

/** 二级密码 UTF-8 编码后允许的最大字节数。 */
export const SECONDARY_PASSWORD_MAX_BYTES = 72;

/** 字符串按 UTF-8 编码后的字节数。 */
export function utf8Length(value: string): number {
  let bytes = 0;
  for (const char of value) {
    const code = char.codePointAt(0) ?? 0;
    bytes += code < 0x80 ? 1 : code < 0x800 ? 2 : code < 0x10000 ? 3 : 4;
  }
  return bytes;
}

/** 二级密码设置表单校验：只校验所选方式的校验字段，新值须满足长度规则、与确认值一致，用登录密码校验时不得等于登录密码。 */
export function validateSecondaryPasswordForm(data: {
  method: SecondaryPasswordCheckMethod;
  currentPassword: string;
  currentSecondaryPassword: string;
  newSecondaryPassword: string;
  confirmSecondaryPassword: string;
}): FieldErrors<SecondaryPasswordField> {
  const errors: FieldErrors<SecondaryPasswordField> = {};
  if (data.method === 'password' && !data.currentPassword) {
    errors.currentPassword = 'secondaryPassword.signInPasswordRequired';
  }
  if (data.method === 'secondary' && !data.currentSecondaryPassword) {
    errors.currentSecondaryPassword = 'secondaryPassword.currentRequired';
  }
  const next = data.newSecondaryPassword;
  if (!next) {
    errors.newSecondaryPassword = 'secondaryPassword.newRequired';
  } else if (Array.from(next).length < SECONDARY_PASSWORD_MIN_CHARS) {
    errors.newSecondaryPassword = 'secondaryPassword.minLength';
  } else if (utf8Length(next) > SECONDARY_PASSWORD_MAX_BYTES) {
    errors.newSecondaryPassword = 'secondaryPassword.maxBytes';
  } else if (data.method === 'password' && next === data.currentPassword) {
    errors.newSecondaryPassword = 'secondaryPassword.sameAsSignIn';
  }
  if (!data.confirmSecondaryPassword) {
    errors.confirmSecondaryPassword = 'secondaryPassword.confirmRequired';
  } else if (next !== data.confirmSecondaryPassword) {
    errors.confirmSecondaryPassword = 'secondaryPassword.mismatch';
  }
  return errors;
}

/** 清除二级密码校验：只要求填写登录密码。 */
export function validateSecondaryPasswordClear(data: { currentPassword: string }): FieldErrors<'currentPassword'> {
  return data.currentPassword ? {} : { currentPassword: 'secondaryPassword.signInPasswordRequired' };
}
