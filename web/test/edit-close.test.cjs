const { test } = require('node:test');
const assert = require('node:assert/strict');
const { setup } = require('./auth-harness.cjs');

/** 加载编辑关闭判定模块。 */
function load(t) {
  const env = setup(async () => ({}));
  t.after(() => env.cleanup());
  return env.loadModule('utils/edit-close.ts');
}

/** 编辑中卡片刚被遮罩、会话未变、未在保存、页面可见的输入。 */
const masked = { open: true, revealed: false, sameSession: true, saving: false, visibility: 'visible' };

test('nothing happens while the editor is not open', t => {
  const { editCloseAction } = load(t);
  assert.equal(editCloseAction({ ...masked, open: false }), 'none');
  assert.equal(editCloseAction({ ...masked, open: false, revealed: true }), 'none');
});

test('nothing happens while the edited card is still revealed', t => {
  const { editCloseAction } = load(t);
  assert.equal(editCloseAction({ ...masked, revealed: true }), 'none');
  assert.equal(editCloseAction({ ...masked, revealed: true, visibility: 'hidden' }), 'none');
});

test('a changed session closes without a notice', t => {
  const { editCloseAction } = load(t);
  assert.equal(editCloseAction({ ...masked, sameSession: false }), 'close');
  assert.equal(editCloseAction({ ...masked, sameSession: false, visibility: 'hidden' }), 'close');
  assert.equal(editCloseAction({ ...masked, sameSession: false, saving: true }), 'close');
});

test('a save in progress closes without the closing notice', t => {
  const { editCloseAction } = load(t);
  assert.equal(editCloseAction({ ...masked, saving: true }), 'close');
  assert.equal(editCloseAction({ ...masked, saving: true, visibility: 'hidden' }), 'close');
});

test('masking on a visible page closes and notifies at once', t => {
  const { editCloseAction } = load(t);
  assert.equal(editCloseAction(masked), 'closeAndNotify');
});

test('masking on a hidden page closes and notifies once visible', t => {
  const { editCloseAction } = load(t);
  assert.equal(editCloseAction({ ...masked, visibility: 'hidden' }), 'closeAndNotifyLater');
});
