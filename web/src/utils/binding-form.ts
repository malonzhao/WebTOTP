import { checkSecret, SECRET_MAX_LENGTH } from './secret';
import type { FieldErrors } from './validation';

/** 添加账号表单的字段值。 */
export interface BindingDraft {
  platformId: string;
  accountName: string;
  secret: string;
}

/** 添加账号表单的初始值。 */
export const emptyBinding: BindingDraft = { platformId: '', accountName: '', secret: '' };

/** 密钥输入当前应显示的错误 i18n 键，长度不足只在提交或离开输入框后提示，无错误时为空串。 */
export function secretErrorKey(value: string, submitting: boolean, blurred: boolean): string {
  const { secret, error } = checkSecret(value);
  if (error === 'uri') return 'validation.secret.uri';
  if (error === 'alphabet') return 'validation.secret.alphabet';
  if (error !== 'length') return '';
  if (secret.length > SECRET_MAX_LENGTH) return 'validation.secret.tooLong';
  if (!secret) return submitting ? 'validation.required' : '';
  return submitting || blurred ? 'validation.secret.tooShort' : '';
}

/** 提交添加账号表单时的校验结果，值为各字段错误的 i18n 键。 */
export function validateBinding(draft: BindingDraft): FieldErrors<keyof BindingDraft> {
  const errors: FieldErrors<keyof BindingDraft> = {};
  if (!draft.platformId.trim()) errors.platformId = 'validation.required';
  if (!draft.accountName.trim()) errors.accountName = 'validation.required';
  const secret = secretErrorKey(draft.secret, true, false);
  if (secret) errors.secret = secret;
  return errors;
}

/** 删除失败时显示的错误 i18n 键，平台仍被绑定引用时给出专门提示。 */
export function deleteErrorKey(kind: 'binding' | 'platform', inUse: boolean): string {
  if (kind === 'binding') return 'errors.deleteUserPlatformFailed';
  return inUse ? 'platforms.inUse' : 'errors.deletePlatformFailed';
}

/** 保存平台失败时显示的错误 i18n 键。 */
export function platformSaveErrorKey(editing: boolean): string {
  return editing ? 'errors.updatePlatformFailed' : 'errors.createPlatformFailed';
}
