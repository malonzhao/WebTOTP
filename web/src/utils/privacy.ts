/** 遮罩时代替账户名显示的文本，与账户名长度无关。 */
export const MASKED_ACCOUNT = '******';

/** 遮罩时代替验证码两组数字显示的文本。 */
export const MASKED_CODE = ['***', '***'] as const;

/** 返回界面上应显示的账户名：所在卡片明文显示且已取得账户名时为原名，否则为遮罩文本。 */
export function displayAccount(name: string | undefined, revealed: boolean): string {
  return revealed && name !== undefined ? name : MASKED_ACCOUNT;
}

/** 需要明文的操作下一步的去向：直接执行、引导设置二级密码，或先验证二级密码。 */
export type RevealGate = 'proceed' | 'guide' | 'verify';

/** 按是否已设二级密码与验证窗口是否开启决定需要明文的操作下一步去向，未设时即使窗口开着也引导设置，未知是否已设且窗口未开时交给服务端验证判断。 */
export function revealGate(hasSecondaryPassword: boolean | undefined, windowOpen: boolean): RevealGate {
  if (hasSecondaryPassword === false) return 'guide';
  return windowOpen ? 'proceed' : 'verify';
}

/** 返回距截止时刻还剩的整秒数，向上取整且不小于 0。 */
export function secondsLeft(deadline: number, now: number): number {
  return Math.max(0, Math.ceil((deadline - now) / 1000));
}

/** 在渲染时才按所指绑定的遮罩状态翻译的账户提示，account 只在提示产生时卡片已显示才记录，maskedKey 为遮罩时改用的不含账户名的文案。 */
export interface AccountNotice {
  key: string;
  bindingId: string;
  account?: string;
  maskedKey?: string;
}

/** 提示内容：已翻译好的文本，或在渲染时翻译的账户提示。 */
export type Notice = string | AccountNotice;

/** 按提示所指绑定当前是否明文显示把提示翻译为显示文本。 */
export function noticeText(
  notice: Notice,
  revealed: ReadonlySet<string>,
  translate: (key: string, params?: { account: string }) => string,
): string {
  if (typeof notice === 'string') return notice;
  const shown = revealed.has(notice.bindingId) && notice.account !== undefined;
  if (!shown && notice.maskedKey) return translate(notice.maskedKey);
  return translate(notice.key, { account: displayAccount(notice.account, shown) });
}
