const { test } = require('node:test');
const assert = require('node:assert/strict');
const { setup } = require('./auth-harness.cjs');

function load(t) {
  const env = setup(async () => ({}));
  t.after(() => env.cleanup());
  return env.loadModule('utils/validation.ts');
}

const change = overrides => ({ currentPassword: 'Oldpass1!', newPassword: 'Abcdefg1#', confirmPassword: 'Abcdefg1#', ...overrides });

test('a legacy password shorter than 8 characters passes login validation', t => {
  const { validateLogin } = load(t);
  assert.deepEqual({ ...validateLogin({ username: 'ab', password: 'short' }) }, {});
});

test('login validation still rejects empty fields', t => {
  const { validateLogin } = load(t);
  assert.deepEqual({ ...validateLogin({ username: '', password: '' }) }, { username: 'auth.usernameRequired', password: 'auth.passwordRequired' });
});

test('a new password with a special character outside the earlier list is accepted', t => {
  const { validatePasswordChange } = load(t);
  assert.deepEqual({ ...validatePasswordChange(change({})) }, {});
});

test('a new password without any non-alphanumeric character is rejected', t => {
  const { validatePasswordChange } = load(t);
  assert.equal(validatePasswordChange(change({ newPassword: 'Abcdefg12', confirmPassword: 'Abcdefg12' })).newPassword, 'auth.passwordStrength');
});

test('a new password equal to the current one is rejected', t => {
  const { validatePasswordChange } = load(t);
  const errors = validatePasswordChange(change({ currentPassword: 'Abcdefg1#' }));
  assert.equal(errors.newPassword, 'auth.newPasswordSameAsCurrent');
});

test('existing length and confirmation rules still apply', t => {
  const { validatePasswordChange } = load(t);
  assert.equal(validatePasswordChange(change({ newPassword: 'Ab1#', confirmPassword: 'Ab1#' })).newPassword, 'auth.passwordMinLength');
  assert.equal(validatePasswordChange(change({ confirmPassword: 'Other1#aa' })).confirmPassword, 'auth.passwordsDoNotMatch');
});

const secondary = overrides => ({
  method: 'password',
  currentPassword: 'Admin-Secret-123',
  currentSecondaryPassword: '',
  newSecondaryPassword: 'reveal-me',
  confirmSecondaryPassword: 'reveal-me',
  ...overrides,
});

test('a valid secondary password form passes with either verification method', t => {
  const { validateSecondaryPasswordForm } = load(t);
  assert.deepEqual({ ...validateSecondaryPasswordForm(secondary({})) }, {});
  assert.deepEqual({ ...validateSecondaryPasswordForm(secondary({ method: 'secondary', currentPassword: '', currentSecondaryPassword: 'old-one' })) }, {});
});

test('each secondary password field is required, and only the chosen check field is checked', t => {
  const { validateSecondaryPasswordForm } = load(t);
  const empty = { currentPassword: '', currentSecondaryPassword: '', newSecondaryPassword: '', confirmSecondaryPassword: '' };
  assert.deepEqual({ ...validateSecondaryPasswordForm({ method: 'password', ...empty }) }, {
    currentPassword: 'secondaryPassword.signInPasswordRequired',
    newSecondaryPassword: 'secondaryPassword.newRequired',
    confirmSecondaryPassword: 'secondaryPassword.confirmRequired',
  });
  assert.deepEqual({ ...validateSecondaryPasswordForm({ method: 'secondary', ...empty }) }, {
    currentSecondaryPassword: 'secondaryPassword.currentRequired',
    newSecondaryPassword: 'secondaryPassword.newRequired',
    confirmSecondaryPassword: 'secondaryPassword.confirmRequired',
  });
});

test('a secondary password shorter than 6 characters is rejected, counting characters rather than bytes or UTF-16 units', t => {
  const { validateSecondaryPasswordForm } = load(t);
  const check = value => validateSecondaryPasswordForm(secondary({ newSecondaryPassword: value, confirmSecondaryPassword: value })).newSecondaryPassword;
  assert.equal(check('abc12'), 'secondaryPassword.minLength');
  assert.equal(check('abc123'), undefined);
  assert.equal(check('密码密码密'), 'secondaryPassword.minLength');
  assert.equal(check('密码密码密码'), undefined);
  assert.equal(check('😀😀😀😀😀'), 'secondaryPassword.minLength');
  assert.equal(check('😀😀😀😀😀😀'), undefined);
});

test('a secondary password longer than 72 bytes in UTF-8 is rejected', t => {
  const { validateSecondaryPasswordForm } = load(t);
  const check = value => validateSecondaryPasswordForm(secondary({ newSecondaryPassword: value, confirmSecondaryPassword: value })).newSecondaryPassword;
  assert.equal(check('a'.repeat(72)), undefined);
  assert.equal(check('a'.repeat(73)), 'secondaryPassword.maxBytes');
  assert.equal(check('密'.repeat(24)), undefined);
  assert.equal(check('密'.repeat(24) + 'a'), 'secondaryPassword.maxBytes');
});

test('the secondary password confirmation must match the new value', t => {
  const { validateSecondaryPasswordForm } = load(t);
  assert.equal(validateSecondaryPasswordForm(secondary({ confirmSecondaryPassword: 'reveal-me!' })).confirmSecondaryPassword, 'secondaryPassword.mismatch');
});

test('a new secondary password equal to the sign-in password is rejected only when verifying with the sign-in password', t => {
  const { validateSecondaryPasswordForm } = load(t);
  const same = { currentPassword: 'Secret123!', newSecondaryPassword: 'Secret123!', confirmSecondaryPassword: 'Secret123!' };
  assert.equal(validateSecondaryPasswordForm(secondary(same)).newSecondaryPassword, 'secondaryPassword.sameAsSignIn');
  assert.equal(validateSecondaryPasswordForm(secondary({ ...same, method: 'secondary', currentSecondaryPassword: 'old-one' })).newSecondaryPassword, undefined);
});

test('clearing the secondary password requires the sign-in password', t => {
  const { validateSecondaryPasswordClear } = load(t);
  assert.deepEqual({ ...validateSecondaryPasswordClear({ currentPassword: '' }) }, { currentPassword: 'secondaryPassword.signInPasswordRequired' });
  assert.deepEqual({ ...validateSecondaryPasswordClear({ currentPassword: 'x' }) }, {});
});

test('the UTF-8 length matches the encoded byte count', t => {
  const { utf8Length } = load(t);
  for (const value of ['', 'abc', 'é', '密码', '😀', 'a密😀é', '\ud800']) {
    assert.equal(utf8Length(value), Buffer.byteLength(value, 'utf8'), JSON.stringify(value));
  }
});
