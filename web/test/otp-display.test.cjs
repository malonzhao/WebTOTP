const { test } = require('node:test');
const assert = require('node:assert/strict');
const { setup } = require('./auth-harness.cjs');

function load(t) {
  const env = setup(async () => ({}));
  t.after(() => env.cleanup());
  return env.loadModule('utils/otp-display.ts');
}

const entry = (localExpiresAt, wallExpiresAt, token = '123456') => ({
  token, expiresIn: 30, serverTime: 0, expiresAt: 30000, localExpiresAt, wallExpiresAt,
});

test('remaining time uses the earlier of the monotonic and wall clock expiries', t => {
  const { otpRemainingMs, otpRemainingSeconds } = load(t);
  assert.equal(otpRemainingMs(entry(10000, 50000), 4000, 0), 6000);
  assert.equal(otpRemainingMs(entry(50000, 10000), 0, 7000), 3000);
  assert.equal(otpRemainingSeconds(entry(10000, 50000), 4001, 0), 6);
  assert.equal(otpRemainingSeconds(entry(10000, 50000), 10000, 0), 0);
  assert.equal(otpRemainingSeconds(entry(10000, 50000), 12000, 0), 0);
});

test('a missing entry has no remaining time', t => {
  const { otpRemainingMs, otpRemainingSeconds } = load(t);
  assert.equal(otpRemainingMs(undefined, 0, 0), -Infinity);
  assert.equal(otpRemainingSeconds(undefined, 0, 0), 0);
});

test('a valid code is visible with its token and remaining seconds', t => {
  const { codeView } = load(t);
  assert.deepEqual({ ...codeView(entry(30000, 30000), false, 1000, 1000) }, { seconds: 29, fraction: 29 / 30, token: '123456', visible: true });
});

test('an expired, missing, or undecryptable code is hidden', t => {
  const { codeView } = load(t);
  assert.deepEqual({ ...codeView(entry(1000, 1000), false, 2000, 2000) }, { seconds: 0, fraction: 0, token: '123456', visible: false });
  assert.deepEqual({ ...codeView(undefined, false, 0, 0) }, { seconds: 0, fraction: 0, token: undefined, visible: false });
  assert.deepEqual({ ...codeView(entry(30000, 30000), true, 0, 0) }, { seconds: 0, fraction: 0, token: undefined, visible: false });
});

test('the remaining fraction is the share of the period left, clamped to 0..1', t => {
  const { otpRemainingFraction } = load(t);
  assert.equal(otpRemainingFraction(entry(30000, 30000), 15000, 15000), 0.5);
  assert.equal(otpRemainingFraction(entry(30000, 30000), 0, 0), 1);
  assert.equal(otpRemainingFraction(entry(31000, 31000), 0, 0), 1);
  assert.equal(otpRemainingFraction(entry(1000, 1000), 2000, 2000), 0);
  assert.equal(otpRemainingFraction(entry(50000, 10000), 0, 7000), 0.1);
  assert.equal(otpRemainingFraction(entry(60000, 60000), 0, 0, 60000), 1);
  assert.equal(otpRemainingFraction(entry(30000, 30000), 15000, 15000, 60000), 0.25);
});

test('a missing entry has no remaining fraction', t => {
  const { otpRemainingFraction } = load(t);
  assert.equal(otpRemainingFraction(undefined, 0, 0), 0);
});

test('an undecryptable code has no fraction even while its entry is unexpired', t => {
  const { codeView } = load(t);
  assert.equal(codeView(entry(30000, 30000), true, 0, 0).fraction, 0);
  assert.equal(codeView(entry(30000, 30000), false, 0, 0).fraction, 1);
});

test('codes are split after the third digit', t => {
  const { splitCode } = load(t);
  assert.deepEqual([...splitCode('123456')], ['123', '456']);
  assert.deepEqual([...splitCode('12345678')], ['123', '45678']);
});

test('the countdown switches to the expiring text at five seconds and to refresh states at zero', t => {
  const { countdownKey, isExpiring } = load(t);
  assert.equal(countdownKey(6, false), 'dashboard.remaining');
  assert.equal(countdownKey(5, false), 'dashboard.expiring');
  assert.equal(countdownKey(1, true), 'dashboard.expiring');
  assert.equal(countdownKey(0, true), 'dashboard.updating');
  assert.equal(countdownKey(0, false), 'dashboard.waitingRetry');
  assert.equal(isExpiring(6), false);
  assert.equal(isExpiring(5), true);
  assert.equal(isExpiring(1), true);
  assert.equal(isExpiring(0), false);
});
