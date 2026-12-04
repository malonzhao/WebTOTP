const { test } = require('node:test');
const assert = require('node:assert/strict');
const { setup } = require('./auth-harness.cjs');

function fakeDocument(execResult) {
  const record = { appended: [], removed: 0, copied: null, selected: false, range: null };
  const area = {
    value: '', style: {}, attrs: {},
    setAttribute(name, value) { this.attrs[name] = value; },
    select() { record.selected = true; },
    setSelectionRange(start, end) { record.range = [start, end]; },
    remove() { record.removed++; },
  };
  const document = {
    createElement: tag => { assert.equal(tag, 'textarea'); return area; },
    body: { appendChild: node => record.appended.push(node) },
    execCommand(command) {
      assert.equal(command, 'copy');
      record.copied = area.value;
      return execResult;
    },
  };
  return { document, record };
}

function load(globals) {
  const env = setup(async () => ({}), {}, globals);
  const { copyCode } = env.loadModule('utils/copy-code.ts');
  return { env, copyCode };
}

test('copying without navigator.clipboard selects an off-screen textarea and copies six digits', async t => {
  const { document, record } = fakeDocument(true);
  const { env, copyCode } = load({ navigator: {}, document });
  t.after(() => env.cleanup());
  await copyCode('123456');
  assert.equal(record.copied, '123456');
  assert.equal(record.selected, true);
  assert.deepEqual(record.range, [0, 6]);
  assert.equal(record.appended.length, 1);
  assert.equal(record.removed, 1);
});

test('a rejected execCommand reports failure and still removes the textarea', async t => {
  const { document, record } = fakeDocument(false);
  const { env, copyCode } = load({ navigator: {}, document });
  t.after(() => env.cleanup());
  await assert.rejects(() => copyCode('123456'));
  assert.equal(record.removed, 1);
});

test('an available Clipboard API is used and the fallback is untouched', async t => {
  const written = [];
  const { document, record } = fakeDocument(true);
  const navigator = { clipboard: { writeText: async text => { written.push(text); } } };
  const { env, copyCode } = load({ navigator, document });
  t.after(() => env.cleanup());
  await copyCode('654321');
  assert.deepEqual(written, ['654321']);
  assert.equal(record.appended.length, 0);
});

test('a failing Clipboard API write reports failure', async t => {
  const navigator = { clipboard: { writeText: async () => { throw new Error('denied'); } } };
  const { document } = fakeDocument(true);
  const { env, copyCode } = load({ navigator, document });
  t.after(() => env.cleanup());
  await assert.rejects(() => copyCode('654321'));
});
