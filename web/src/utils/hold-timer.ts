import { monotonicNow } from "./clock";

/** 可暂停的一次性计时器的控制接口。 */
export interface HoldTimer {
  hold: () => void;
  release: () => void;
  cancel: () => void;
}

/** 计时器使用的时钟与定时函数，测试时可替换。 */
export interface HoldTimerClock {
  now: () => number;
  setTimeout: (callback: () => void, ms: number) => unknown;
  clearTimeout: (handle: unknown) => void;
}

/** 默认使用单调时钟与全局定时函数的时钟。 */
const defaultClock: HoldTimerClock = {
  now: monotonicNow,
  setTimeout: (callback, ms) => setTimeout(callback, ms),
  clearTimeout: (handle) =>
    clearTimeout(handle as ReturnType<typeof setTimeout>),
};

/** 创建按剩余时间预算到期回调的计时器，持有期间暂停、释放后以剩余时长继续。 */
export function createHoldTimer(
  durationMs: number,
  onExpire: () => void,
  clock: HoldTimerClock = defaultClock,
): HoldTimer {
  let remaining = durationMs;
  let startedAt = 0;
  let handle: unknown;
  let held = false;
  let done = false;

  const start = () => {
    startedAt = clock.now();
    handle = clock.setTimeout(() => {
      done = true;
      handle = undefined;
      onExpire();
    }, remaining);
  };
  const stop = () => {
    if (handle !== undefined) clock.clearTimeout(handle);
    handle = undefined;
  };

  start();
  return {
    hold: () => {
      if (done || held) return;
      held = true;
      stop();
      remaining = Math.max(0, remaining - (clock.now() - startedAt));
    },
    release: () => {
      if (done || !held) return;
      held = false;
      start();
    },
    cancel: () => {
      done = true;
      stop();
    },
  };
}
