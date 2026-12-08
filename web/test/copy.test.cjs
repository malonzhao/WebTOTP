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
  const { copyCode, copyCodeAsync } = env.loadModule('utils/copy-code.ts');
  return { env, copyCode, copyCodeAsync };
}

/** 记录构造参数的 ClipboardItem 替身。 */
class FakeClipboardItem {
  constructor(items) { this.items = items; }
}

/** 记录写入内容、可选择拒绝写入的 Clipboard API 替身，write 会读出每个条目中 Promise 的 Blob 文本。 */
function fakeClipboard({ rejectWrite = false } = {}) {
  const record = { writeCalls: 0, written: [], writeText: [] };
  const clipboard = {
    async write(items) {
      record.writeCalls++;
      for (const item of items) {
        const blob = await item.items['text/plain'];
        record.written.push(await blob.text());
      }
      if (rejectWrite) throw new Error('denied');
    },
    async writeText(text) { record.writeText.push(text); },
  };
  return { clipboard, record };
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

test('a pending code is written through ClipboardItem in a secure context before it arrives', async t => {
  const { clipboard, record } = fakeClipboard();
  const { document, record: selection } = fakeDocument(true);
  const { env, copyCodeAsync } = load({ navigator: { clipboard }, document, ClipboardItem: FakeClipboardItem, Blob, isSecureContext: true });
  t.after(() => env.cleanup());
  let resolve;
  const code = new Promise(done => { resolve = done; });
  const copying = copyCodeAsync(code);
  assert.equal(record.writeCalls, 1);
  resolve('123456');
  await copying;
  assert.deepEqual(record.written, ['123456']);
  assert.deepEqual(record.writeText, []);
  assert.equal(selection.appended.length, 0);
});

test('a failed code fetch rejects the ClipboardItem write and nothing is copied', async t => {
  const { clipboard, record } = fakeClipboard();
  const { document } = fakeDocument(true);
  const { env, copyCodeAsync } = load({ navigator: { clipboard }, document, ClipboardItem: FakeClipboardItem, Blob, isSecureContext: true });
  t.after(() => env.cleanup());
  await assert.rejects(() => copyCodeAsync(Promise.reject(new Error('fetch failed'))), /fetch failed/);
  assert.deepEqual(record.written, []);
});

test('a refused ClipboardItem write reports failure', async t => {
  const { clipboard } = fakeClipboard({ rejectWrite: true });
  const { document } = fakeDocument(true);
  const { env, copyCodeAsync } = load({ navigator: { clipboard }, document, ClipboardItem: FakeClipboardItem, Blob, isSecureContext: true });
  t.after(() => env.cleanup());
  await assert.rejects(() => copyCodeAsync(Promise.resolve('123456')), /denied/);
});

test('outside a secure context the code is awaited and copied with the selection fallback', async t => {
  const { document, record } = fakeDocument(true);
  const { env, copyCodeAsync } = load({ navigator: {}, document, ClipboardItem: FakeClipboardItem, Blob, isSecureContext: false });
  t.after(() => env.cleanup());
  await copyCodeAsync(Promise.resolve('654321'));
  assert.equal(record.copied, '654321');
  assert.equal(record.removed, 1);
});

test('without ClipboardItem the code is awaited and written with writeText', async t => {
  const { clipboard, record } = fakeClipboard();
  const { document } = fakeDocument(true);
  const { env, copyCodeAsync } = load({ navigator: { clipboard }, document, Blob, isSecureContext: true });
  t.after(() => env.cleanup());
  await copyCodeAsync(Promise.resolve('654321'));
  assert.equal(record.writeCalls, 0);
  assert.deepEqual(record.writeText, ['654321']);
});

test('a failed code fetch on the fallback path copies nothing', async t => {
  const { document, record } = fakeDocument(true);
  const { env, copyCodeAsync } = load({ navigator: {}, document, isSecureContext: false });
  t.after(() => env.cleanup());
  await assert.rejects(() => copyCodeAsync(Promise.reject(new Error('fetch failed'))), /fetch failed/);
  assert.equal(record.copied, null);
  assert.equal(record.appended.length, 0);
});
