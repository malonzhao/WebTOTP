const { test } = require('node:test');
const assert = require('node:assert/strict');
const { setup } = require('./auth-harness.cjs');

function load(t) {
  const env = setup(async () => ({}));
  t.after(() => env.cleanup());
  return env.loadModule('utils/binding-form.ts');
}

const validSecret = 'JBSWY3DPEHPK3PXP';

test('format errors in the secret are reported while typing', t => {
  const { secretErrorKey } = load(t);
  assert.equal(secretErrorKey('otpauth://totp/x?secret=ABC', false, false), 'validation.secret.uri');
  assert.equal(secretErrorKey('JBSWY3DP!', false, false), 'validation.secret.alphabet');
  assert.equal(secretErrorKey('A'.repeat(257), false, false), 'validation.secret.tooLong');
  assert.equal(secretErrorKey(validSecret, false, false), '');
});

test('a short secret is reported only after leaving the field or submitting', t => {
  const { secretErrorKey } = load(t);
  assert.equal(secretErrorKey('JBSW', false, false), '');
  assert.equal(secretErrorKey('JBSW', false, true), 'validation.secret.tooShort');
  assert.equal(secretErrorKey('JBSW', true, false), 'validation.secret.tooShort');
});

test('an empty secret is required only on submit', t => {
  const { secretErrorKey } = load(t);
  assert.equal(secretErrorKey('', false, true), '');
  assert.equal(secretErrorKey(' - ', true, false), 'validation.required');
});

test('binding validation lists missing fields in form order', t => {
  const { validateBinding, emptyBinding } = load(t);
  const errors = validateBinding({ ...emptyBinding, accountName: '   ' });
  assert.deepEqual(Object.entries(errors), [
    ['platformId', 'validation.required'],
    ['accountName', 'validation.required'],
    ['secret', 'validation.required'],
  ]);
});

test('a complete binding passes validation', t => {
  const { validateBinding } = load(t);
  const errors = validateBinding({ platformId: 'p1', accountName: 'me@example.com', secret: 'jbsw y3dp-ehpk 3pxp' });
  assert.deepEqual({ ...errors }, {});
});

test('delete and save failures select the matching message', t => {
  const { deleteErrorKey, platformSaveErrorKey } = load(t);
  assert.equal(deleteErrorKey('binding', true), 'errors.deleteUserPlatformFailed');
  assert.equal(deleteErrorKey('platform', true), 'platforms.inUse');
  assert.equal(deleteErrorKey('platform', false), 'errors.deletePlatformFailed');
  assert.equal(platformSaveErrorKey(true), 'errors.updatePlatformFailed');
  assert.equal(platformSaveErrorKey(false), 'errors.createPlatformFailed');
});
