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

test('setup links are reported as unsupported or unreadable', t => {
  const { secretErrorKey } = load(t);
  const base = 'otpauth://totp/x?secret=JBSWY3DPEHPK3PXP';
  assert.equal(secretErrorKey('otpauth://hotp/x?secret=JBSWY3DPEHPK3PXP&counter=1', false, false), 'validation.secret.uriUnsupported');
  assert.equal(secretErrorKey(base + '&digits=8', false, false), 'validation.secret.uriUnsupported');
  assert.equal(secretErrorKey(base + '&algorithm=SHA256', false, false), 'validation.secret.uriUnsupported');
  assert.equal(secretErrorKey('otpauth://totp/x?issuer=a', false, false), 'validation.secret.uri');
  assert.equal(secretErrorKey('otpauth://totp', false, false), 'validation.secret.uri');
  assert.equal(secretErrorKey('otpauth://totp/%zz?secret=JBSWY3DPEHPK3PXP', false, false), 'validation.secret.uri');
  assert.equal(secretErrorKey(base, false, false), 'validation.secret.uri');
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

test('binding edit validation requires a platform and a non-blank account name', t => {
  const { validateBindingEdit } = load(t);
  const errors = validateBindingEdit({ platformId: '', accountName: '  ' });
  assert.deepEqual(Object.entries(errors), [
    ['platformId', 'validation.required'],
    ['accountName', 'validation.required'],
  ]);
});

test('a complete binding edit passes validation without a secret', t => {
  const { validateBindingEdit } = load(t);
  assert.deepEqual({ ...validateBindingEdit({ platformId: 'p1', accountName: ' alice@work ' }) }, {});
});
