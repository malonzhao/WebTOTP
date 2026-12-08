const { test } = require('node:test');
const assert = require('node:assert/strict');
const { setup } = require('./auth-harness.cjs');

function load(t) {
  const env = setup(async () => ({}));
  t.after(() => env.cleanup());
  return env.loadModule('utils/otp-display.ts');
}

const entry = (localExpiresAt, wallExpiresAt, expiresAt = 30000) => ({
  expiresIn: 30, serverTime: 0, expiresAt, localExpiresAt, wallExpiresAt,
});

/** 已显示卡片的明文验证码，默认属于服务端 30000 结束的周期。 */
const shown = (token = '123456', expiresAt = 30000) => ({ token, expiresAt });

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

test('a valid code of a shown card is visible with the plain token and remaining seconds', t => {
  const { codeView } = load(t);
  assert.deepEqual({ ...codeView(entry(30000, 30000), shown(), false, 1000, 1000) }, { seconds: 29, fraction: 29 / 30, token: '123456', visible: true });
});

test('a masked card has no token but keeps its countdown and visibility from the code window', t => {
  const { codeView } = load(t);
  assert.deepEqual({ ...codeView(entry(30000, 30000), undefined, false, 1000, 1000) }, { seconds: 29, fraction: 29 / 30, token: undefined, visible: true });
  assert.deepEqual({ ...codeView(entry(1000, 1000), undefined, false, 2000, 2000) }, { seconds: 0, fraction: 0, token: undefined, visible: false });
});

test('plain text of another step than the code window gives no token', t => {
  const { codeView } = load(t);
  assert.deepEqual({ ...codeView(entry(30000, 30000, 60000), shown('123456', 30000), false, 1000, 1000) }, { seconds: 29, fraction: 29 / 30, token: undefined, visible: true });
  assert.deepEqual({ ...codeView(entry(30000, 30000, 30000), shown('654321', 60000), false, 1000, 1000) }, { seconds: 29, fraction: 29 / 30, token: undefined, visible: true });
});

test('an expired, missing, or undecryptable code is hidden without a token', t => {
  const { codeView } = load(t);
  assert.deepEqual({ ...codeView(entry(1000, 1000), shown(), false, 2000, 2000) }, { seconds: 0, fraction: 0, token: undefined, visible: false });
  assert.deepEqual({ ...codeView(undefined, shown(), false, 0, 0) }, { seconds: 0, fraction: 0, token: undefined, visible: false });
  assert.deepEqual({ ...codeView(entry(30000, 30000), shown(), true, 0, 0) }, { seconds: 0, fraction: 0, token: undefined, visible: false });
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
  assert.equal(codeView(entry(30000, 30000), shown(), true, 0, 0).fraction, 0);
  assert.equal(codeView(entry(30000, 30000), shown(), false, 0, 0).fraction, 1);
  assert.equal(codeView(entry(30000, 30000), undefined, false, 0, 0).fraction, 1);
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

test('an unavailable card disables the copy button natively without aria-disabled', t => {
  const { copyButtonState } = load(t);
  assert.deepEqual({ ...copyButtonState({ unavailable: true, copyable: false, copying: false }) }, { disabled: true, ariaDisabled: false, busy: false });
});

test('the copy button stays enabled but aria-disabled in the gap between periods', t => {
  const { copyButtonState } = load(t);
  assert.deepEqual({ ...copyButtonState({ unavailable: false, copyable: false, copying: false }) }, { disabled: false, ariaDisabled: true, busy: false });
});

test('a revealed card pending refresh keeps the copy button enabled but aria-disabled', t => {
  const { copyButtonState } = load(t);
  const state = copyButtonState({ unavailable: false, copyable: false, copying: false });
  assert.equal(state.disabled, false);
  assert.equal(state.ariaDisabled, true);
});

test('a copying button is busy and aria-disabled without being natively disabled', t => {
  const { copyButtonState } = load(t);
  assert.deepEqual({ ...copyButtonState({ unavailable: false, copyable: true, copying: true }) }, { disabled: false, ariaDisabled: true, busy: true });
});

test('a ready copy button has no disabled, aria-disabled or busy state', t => {
  const { copyButtonState } = load(t);
  assert.deepEqual({ ...copyButtonState({ unavailable: false, copyable: true, copying: false }) }, { disabled: false, ariaDisabled: false, busy: false });
});
