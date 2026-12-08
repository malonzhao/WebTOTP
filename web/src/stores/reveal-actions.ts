import { errorStatus } from '../services/api/errors';
import { userPlatformsService, type RevealPurpose, type RevealResponse } from '../services/api/user-platforms';
import { monotonicNow, wallNow } from '../utils/clock';
import { otpRemainingMs, type OTPEntry } from '../utils/otp-display';
import { reportError } from '../utils/report-error';
import { useAuthStore, type AuthState } from './auth.store';
import { sessionEndedOrUserChanged } from './privacy-events';
import { maskGeneration, usePrivacyStore, type PlainCard } from './privacy.store';
import { useUserPlatformsStore } from './user-platforms.store';

/** 刷新已显示卡片的请求失败后，下一次自动刷新该卡片前的等待毫秒数。 */
export const REFRESH_BACKOFF_MS = 5000;

/** 揭示未成功的原因：需要重新验证、未设置二级密码、请求失败，或结果因遮罩全部卡片或会话变化而作废。 */
export type RevealFailure = 'needsVerification' | 'notSet' | 'failed' | 'discarded';

/** 显示一张卡片的结果。 */
export type ShowCardResult = { status: 'shown' } | { status: RevealFailure };

/** 为复制取得一张卡片验证码的结果，fetched 时带验证码。 */
export type CopyCardResult = { status: 'fetched'; token: string } | { status: RevealFailure };

/** 发出揭示请求时的遮罩代数与会话，用于判断结果到达时是否仍然有效。 */
interface Ticket {
  generation: number;
  session: AuthState;
}

/** 正在刷新明文的卡片 id。 */
const refreshing = new Set<string>();

/** 刷新失败的卡片在单调时钟上可以再次自动刷新的时刻。 */
const refreshRetryAt = new Map<string, number>();

/** 记录当前的遮罩代数与会话。 */
const ticket = (): Ticket => ({ generation: maskGeneration(), session: useAuthStore.getState() });

/** 判断请求发出后是否既没有遮罩全部卡片，也没有结束会话或切换用户。 */
const stillCurrent = ({ generation, session }: Ticket): boolean =>
  generation === maskGeneration() && !sessionEndedOrUserChanged(useAuthStore.getState(), session);

/** 用揭示响应构造卡片明文，卡片授权的到期时刻按响应中的服务端时间换算到本地墙钟。 */
function plainCard(response: RevealResponse, receivedAt: number): PlainCard {
  if (response.cardGrant === undefined || response.cardGrantExpiresAt === undefined) {
    throw new Error('Reveal response for showing a card has no card grant');
  }
  return {
    accountName: response.accountName,
    token: response.token,
    expiresAt: response.expiresAt,
    cardGrant: response.cardGrant,
    cardDeadline: receivedAt + (response.cardGrantExpiresAt - response.serverTime),
  };
}

/** 把用户操作中揭示请求的错误归类：403 结束仍使用该授权的窗口，409 在本地记下未设置二级密码，其余报告为失败。 */
function actionFailure(error: unknown, grant: string): RevealFailure {
  const status = errorStatus(error);
  if (status === 403) {
    const privacy = usePrivacyStore.getState();
    if (privacy.grant?.value === grant) privacy.endWindow();
    return 'needsVerification';
  }
  if (status === 409) {
    useAuthStore.getState().noteSecondaryPasswordNotSet();
    return 'notSet';
  }
  reportError('Binding reveal failed', error);
  return 'failed';
}

/** 用窗口授权以指定用途揭示一张卡片，窗口未开时不发请求。 */
async function revealWithWindow(
  id: string,
  purpose: RevealPurpose,
): Promise<{ status: 'ok'; response: RevealResponse; receivedAt: number } | { status: RevealFailure }> {
  const privacy = usePrivacyStore.getState();
  if (!privacy.windowOpen() || privacy.grant === null) return { status: 'needsVerification' };
  const grant = privacy.grant.value;
  const start = ticket();
  try {
    const response = await userPlatformsService.reveal(id, { grant, purpose });
    if (!stillCurrent(start)) return { status: 'discarded' };
    return { status: 'ok', response, receivedAt: Date.now() };
  } catch (error) {
    if (!stillCurrent(start)) return { status: 'discarded' };
    return { status: actionFailure(error, grant) };
  }
}

/** 用窗口授权取得一张卡片的账户名与验证码，存入明文并把卡片标记为已显示。 */
export async function showCard(id: string): Promise<ShowCardResult> {
  const result = await revealWithWindow(id, 'show');
  if (result.status !== 'ok') return result;
  try {
    usePrivacyStore.getState().reveal(id, plainCard(result.response, result.receivedAt));
  } catch (error) {
    reportError('Binding reveal failed', error);
    return { status: 'failed' };
  }
  return { status: 'shown' };
}

/** 用窗口授权取得一张卡片当前的验证码供复制，不存储明文，卡片保持遮罩。 */
export async function copyCard(id: string): Promise<CopyCardResult> {
  const result = await revealWithWindow(id, 'copy');
  if (result.status !== 'ok') return result;
  return { status: 'fetched', token: result.response.token };
}

/** 判断已显示卡片的明文所在周期是否已结束：批量验证码已进入更晚的周期，或同一周期已过期。 */
function stepEnded(card: PlainCard, entry: OTPEntry | undefined, monotonic: number, wall: number): boolean {
  if (entry === undefined) return false;
  if (entry.expiresAt !== card.expiresAt) return entry.expiresAt > card.expiresAt;
  return otpRemainingMs(entry, monotonic, wall) <= 0;
}

/** 用卡片授权刷新一张已显示卡片的明文，403 或 409 时只遮罩这张卡片，其他失败在退避后重试。 */
async function refreshCard(id: string, card: PlainCard): Promise<void> {
  refreshing.add(id);
  const start = ticket();
  try {
    const response = await userPlatformsService.reveal(id, { grant: card.cardGrant, purpose: 'show' });
    if (!stillCurrent(start)) return;
    refreshRetryAt.delete(id);
    usePrivacyStore.getState().updatePlain(id, {
      accountName: response.accountName,
      token: response.token,
      expiresAt: response.expiresAt,
    });
  } catch (error) {
    if (!stillCurrent(start)) return;
    const status = errorStatus(error);
    if (status === 403 || status === 409) {
      if (status === 409) useAuthStore.getState().noteSecondaryPasswordNotSet();
      const privacy = usePrivacyStore.getState();
      if (privacy.plain.get(id)?.cardGrant === card.cardGrant) privacy.hide(id);
      return;
    }
    reportError('Shown binding refresh failed', error);
    refreshRetryAt.set(id, monotonicNow() + REFRESH_BACKOFF_MS);
  } finally {
    refreshing.delete(id);
  }
}

/** 对给定卡片中验证码周期已结束的已显示卡片，用各自的卡片授权刷新明文。 */
export async function refreshShown(ids: readonly string[]): Promise<void> {
  const { revealed, plain } = usePrivacyStore.getState();
  const { otpData } = useUserPlatformsStore.getState();
  const monotonic = monotonicNow();
  const wall = wallNow();
  const due: [string, PlainCard][] = [];
  for (const id of new Set(ids)) {
    const card = plain.get(id);
    if (card === undefined || !revealed.has(id) || refreshing.has(id)) continue;
    if ((refreshRetryAt.get(id) ?? -Infinity) > monotonic) continue;
    if (stepEnded(card, otpData.get(id), monotonic, wall)) due.push([id, card]);
  }
  await Promise.all(due.map(([id, card]) => refreshCard(id, card)));
}
