const { test } = require('node:test');
const assert = require('node:assert/strict');
const { setup } = require('./auth-harness.cjs');

/** 加载遮罩显示辅助函数。 */
function load(t) {
  const env = setup(async () => ({}));
  t.after(() => env.cleanup());
  return env.loadModule('utils/privacy.ts');
}

/** 把 key 与账户参数原样拼出的翻译替身。 */
const translate = (key, params) => (params ? `${key}(${params.account})` : key);

test('account names are masked unless revealed', t => {
  const { displayAccount, MASKED_ACCOUNT } = load(t);
  assert.equal(MASKED_ACCOUNT, '******');
  assert.equal(displayAccount('alice@example.com', false), '******');
  assert.equal(displayAccount('a', false), '******');
  assert.equal(displayAccount('alice@example.com', true), 'alice@example.com');
});

/** 只有给定绑定明文显示时的状态集合。 */
const shownSet = (...ids) => new Set(ids);

test('a plain notice is shown as it is whatever cards are shown', t => {
  const { noticeText } = load(t);
  assert.equal(noticeText('Saved.', shownSet(), translate), 'Saved.');
  assert.equal(noticeText('Saved.', shownSet('a'), translate), 'Saved.');
  assert.equal(noticeText('', shownSet(), translate), '');
});

test('an account notice follows the state of its own binding at render time', t => {
  const { noticeText } = load(t);
  const notice = { key: 'dashboard.deletedUndoable', account: 'alice@example.com', bindingId: 'a' };
  assert.equal(noticeText(notice, shownSet('a'), translate), 'dashboard.deletedUndoable(alice@example.com)');
  assert.equal(noticeText(notice, shownSet(), translate), 'dashboard.deletedUndoable(******)');
  assert.equal(noticeText(notice, shownSet('b'), translate), 'dashboard.deletedUndoable(******)');
  assert.equal(noticeText(notice, shownSet('a', 'b'), translate), 'dashboard.deletedUndoable(alice@example.com)');
});

test('a notice with a masked key drops the account name while its binding is masked', t => {
  const { noticeText } = load(t);
  const notice = { key: 'dashboard.copiedAccount', maskedKey: 'dashboard.copiedCode', account: 'alice@example.com', bindingId: 'a' };
  assert.equal(noticeText(notice, shownSet('a'), translate), 'dashboard.copiedAccount(alice@example.com)');
  assert.equal(noticeText(notice, shownSet(), translate), 'dashboard.copiedCode');
  assert.equal(noticeText(notice, shownSet('b'), translate), 'dashboard.copiedCode');
});

test('an action that needs plain text proceeds when revealed and otherwise guides or verifies', t => {
  const { revealGate } = load(t);
  assert.equal(revealGate(true, true), 'proceed');
  assert.equal(revealGate(true, false), 'proceed');
  assert.equal(revealGate(false, false), 'guide');
  assert.equal(revealGate(false, true), 'verify');
  assert.equal(revealGate(false, undefined), 'verify');
});

test('the throttle countdown rounds up and stops at zero', t => {
  const { secondsLeft } = load(t);
  assert.equal(secondsLeft(30_000, 0), 30);
  assert.equal(secondsLeft(30_000, 100), 30);
  assert.equal(secondsLeft(30_000, 29_001), 1);
  assert.equal(secondsLeft(30_000, 30_000), 0);
  assert.equal(secondsLeft(30_000, 45_000), 0);
});
