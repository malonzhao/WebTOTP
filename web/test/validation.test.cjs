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
