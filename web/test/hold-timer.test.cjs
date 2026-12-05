const { test } = require('node:test');
const assert = require('node:assert/strict');
const { setup } = require('./auth-harness.cjs');

/** 加载计时器模块。 */
function load(t) {
  const env = setup(async () => ({}));
  t.after(() => env.cleanup());
  return env.loadModule('utils/hold-timer.ts');
}

/** 手动推进的假时钟，记录当前挂起的定时器。 */
function fakeClock() {
  const clock = {
    time: 0,
    pending: null,
    now: () => clock.time,
    setTimeout: (callback, ms) => {
      const handle = { callback, at: clock.time + ms };
      clock.pending = handle;
      return handle;
    },
    clearTimeout: handle => {
      if (clock.pending === handle) clock.pending = null;
    },
    advance: ms => {
      clock.time += ms;
      const handle = clock.pending;
      if (handle && handle.at <= clock.time) {
        clock.pending = null;
        handle.callback();
      }
    },
  };
  return clock;
}

test('the timer expires once its budget has passed', t => {
  const { createHoldTimer } = load(t);
  const clock = fakeClock();
  let expired = 0;
  createHoldTimer(8000, () => expired++, clock);
  clock.advance(7999);
  assert.equal(expired, 0);
  clock.advance(1);
  assert.equal(expired, 1);
});

test('holding pauses the budget and releasing resumes with the remainder', t => {
  const { createHoldTimer } = load(t);
  const clock = fakeClock();
  let expired = 0;
  const timer = createHoldTimer(8000, () => expired++, clock);
  clock.advance(3000);
  timer.hold();
  clock.advance(20000);
  assert.equal(expired, 0);
  timer.release();
  assert.equal(clock.pending.at, clock.time + 5000);
  clock.advance(4999);
  assert.equal(expired, 0);
  clock.advance(1);
  assert.equal(expired, 1);
});

test('repeated holds and releases keep a single budget', t => {
  const { createHoldTimer } = load(t);
  const clock = fakeClock();
  let expired = 0;
  const timer = createHoldTimer(8000, () => expired++, clock);
  timer.hold();
  timer.hold();
  clock.advance(1000);
  timer.release();
  timer.release();
  clock.advance(2000);
  timer.hold();
  clock.advance(5000);
  timer.release();
  clock.advance(5999);
  assert.equal(expired, 0);
  clock.advance(1);
  assert.equal(expired, 1);
});

test('a cancelled timer never expires, even after a release', t => {
  const { createHoldTimer } = load(t);
  const clock = fakeClock();
  let expired = 0;
  const timer = createHoldTimer(8000, () => expired++, clock);
  timer.hold();
  timer.cancel();
  timer.release();
  clock.advance(20000);
  assert.equal(expired, 0);
  assert.equal(clock.pending, null);
});
