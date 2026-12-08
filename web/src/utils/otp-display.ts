import type { OTPWindow } from '../services/api/user-platforms';

/** 一个绑定当前验证码的有效窗口，localExpiresAt 与 wallExpiresAt 分别是单调时钟与墙钟上的过期时刻。 */
export type OTPEntry = OTPWindow & { localExpiresAt: number; wallExpiresAt: number };

/** 剩余秒数不超过该值时倒计时以即将过期样式显示。 */
export const EXPIRING_SECONDS = 5;

/** 验证码在给定单调时钟与墙钟读数下的剩余毫秒数，取两个时钟中的较小值。 */
export function otpRemainingMs(entry: OTPEntry | undefined, monotonic: number, wall: number): number {
  if (!entry) return -Infinity;
  return Math.min(entry.localExpiresAt - monotonic, entry.wallExpiresAt - wall);
}

/** 验证码在给定单调时钟与墙钟读数下剩余的整秒数，下限为 0。 */
export function otpRemainingSeconds(entry: OTPEntry | undefined, monotonic: number, wall: number): number {
  return Math.max(0, Math.ceil(otpRemainingMs(entry, monotonic, wall) / 1000));
}

/** 验证码在给定时钟读数下剩余时间占整个周期的比例，限制在 0 到 1 之间。 */
export function otpRemainingFraction(
  entry: OTPEntry | undefined,
  monotonic: number,
  wall: number,
  periodMs = 30_000,
): number {
  if (!entry) return 0;
  const fraction = otpRemainingMs(entry, monotonic, wall) / periodMs;
  return Math.min(1, Math.max(0, fraction));
}

/** 已显示卡片的验证码及其周期在服务端时钟上的结束时刻。 */
export type ShownCode = { token: string; expiresAt: number };

/** 卡片上验证码的显示状态，visible 表示当前周期的验证码有效、可显示或复制，token 只在已显示卡片的明文属于该周期时存在，fraction 为进度条剩余比例。 */
export interface CodeView {
  seconds: number;
  fraction: number;
  token: string | undefined;
  visible: boolean;
}

/** 根据验证码条目、已显示卡片的明文、不可解密标记与时钟读数计算卡片的显示状态。 */
export function codeView(
  entry: OTPEntry | undefined,
  shown: ShownCode | undefined,
  unavailable: boolean,
  monotonic: number,
  wall: number,
): CodeView {
  const seconds = unavailable ? 0 : otpRemainingSeconds(entry, monotonic, wall);
  const visible = seconds > 0;
  const token = visible && shown !== undefined && shown.expiresAt === entry?.expiresAt ? shown.token : undefined;
  const fraction = visible ? otpRemainingFraction(entry, monotonic, wall) : 0;
  return { seconds, fraction, token, visible };
}

/** 把验证码拆成前三位与其余部分，用于分组显示。 */
export function splitCode(token: string): [string, string] {
  return [token.slice(0, 3), token.slice(3)];
}

/** 剩余秒数是否处于即将过期区间。 */
export function isExpiring(seconds: number): boolean {
  return seconds > 0 && seconds <= EXPIRING_SECONDS;
}

/** 倒计时文案对应的 i18n 键，过期后按是否正在刷新区分更新中与等待重试。 */
export function countdownKey(seconds: number, refreshing: boolean): string {
  if (seconds > 0) return isExpiring(seconds) ? 'dashboard.expiring' : 'dashboard.remaining';
  return refreshing ? 'dashboard.updating' : 'dashboard.waitingRetry';
}

/** 决定复制按钮状态的卡片状态：验证码是否不可用、是否可复制、是否正在复制。 */
export interface CopyButtonInput {
  unavailable: boolean;
  copyable: boolean;
  copying: boolean;
}

/** 复制按钮的原生禁用、aria-disabled 与忙碌状态。 */
export interface CopyButtonState {
  disabled: boolean;
  ariaDisabled: boolean;
  busy: boolean;
}

/** 根据卡片状态计算复制按钮的禁用与忙碌状态。 */
export function copyButtonState({ unavailable, copyable, copying }: CopyButtonInput): CopyButtonState {
  return { disabled: unavailable, ariaDisabled: !unavailable && (copying || !copyable), busy: copying };
}
