import { create } from 'zustand';
import { monotonicNow } from '../utils/clock';

/** 验证码倒计时共享的单调时钟读数，只在跨入新的一秒时更新。 */
interface OtpClockState {
  now: number;
}

/** 每秒最多变化一次的倒计时时钟，只由验证码卡片订阅。 */
export const useOtpClock = create<OtpClockState>(() => ({ now: monotonicNow() }));

/** 把时钟推进到 current，仍在同一秒内时保持原状态以免触发订阅者重渲染。 */
export function tickOtpClock(current: number): void {
  useOtpClock.setState(state =>
    Math.floor(state.now / 1000) === Math.floor(current / 1000) ? state : { now: current },
  );
}
