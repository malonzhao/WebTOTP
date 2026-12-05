const { test } = require('node:test');
const assert = require('node:assert/strict');
const { setup } = require('./auth-harness.cjs');

function load(t) {
  const env = setup(async () => ({}));
  t.after(() => env.cleanup());
  return env.loadModule('utils/dialog-focus.ts');
}

test('focus returns to the trigger while it is still in the document', t => {
  const { pickConnected } = load(t);
  const trigger = { isConnected: true };
  const heading = { isConnected: true };
  assert.equal(pickConnected(trigger, heading), trigger);
});

test('focus falls back to the stable target when the trigger was removed', t => {
  const { pickConnected } = load(t);
  const heading = { isConnected: true };
  assert.equal(pickConnected({ isConnected: false }, heading), heading);
  assert.equal(pickConnected(null, heading), heading);
  assert.equal(pickConnected(undefined, heading), heading);
});

test('no target is chosen when neither candidate is in the document', t => {
  const { pickConnected } = load(t);
  assert.equal(pickConnected({ isConnected: false }, { isConnected: false }), null);
  assert.equal(pickConnected(null, undefined), null);
  assert.equal(pickConnected(), null);
});
