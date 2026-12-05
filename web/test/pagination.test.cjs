const { test } = require('node:test');
const assert = require('node:assert/strict');
const { setup } = require('./auth-harness.cjs');

test('pagination appends all rows, stops at the end, resets after creation and deletes without reloading', async t => {
  const calls = [];
  let rows = Array.from({ length: 45 }, (_, i) => ({ id: String(i) }));
  const service = {
    async findAll(page, limit) {
      calls.push(page);
      return { data: rows.slice((page - 1) * limit, page * limit), total: rows.length, hasMore: page * limit < rows.length };
    },
    async create(data) { rows.unshift(data); return data; },
    async delete(id) { rows = rows.filter(row => row.id !== id); },
  };
  const env = setup(undefined, {
    '../services/api/user-platforms': { userPlatformsService: service },
    '../i18n': { __esModule: true, default: { t: key => key } },
  });
  t.after(() => env.cleanup());
  const store = env.loadStore();
  await store.getState().loadUserPlatforms();
  await store.getState().loadMoreUserPlatforms();
  await store.getState().loadMoreUserPlatforms();
  assert.equal(store.getState().userPlatforms.length, 45);
  assert.equal(store.getState().hasMore, false);
  assert.deepEqual(calls, [1, 2, 3]);
  await store.getState().loadMoreUserPlatforms();
  assert.equal(calls.length, 3);
  await store.getState().createUserPlatform({ id: 'new' });
  assert.equal(calls.at(-1), 1);
  assert.equal(store.getState().userPlatforms[0].id, 'new');
  await store.getState().loadMoreUserPlatforms();
  const callsBeforeDelete = calls.length;
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  await store.getState().commitDeletion();
  assert.equal(calls.length, callsBeforeDelete);
  assert.equal(rows.some(row => row.id === 'new'), false);
  assert.equal(store.getState().userPlatforms[0].id, '0');
  assert.equal(store.getState().userPlatforms.length, 39);
  assert.equal(store.getState().total, 45);
  await store.getState().loadMoreUserPlatforms();
  assert.equal(calls.at(-1), 2);
  assert.equal(store.getState().userPlatforms.length, 40);
  assert.equal(store.getState().userPlatforms.at(-1).id, '39');
});

test('search ignores late results and keeps its query when loading more', async t => {
  let resolveOld;
  const calls = [];
  const service = { findAll(page, limit, search) {
    calls.push({ page, search });
    if (search === 'old') return new Promise(resolve => { resolveOld = resolve; });
    return Promise.resolve({ data: [{ id: `new-${page}` }], total: 2, hasMore: page === 1 });
  }};
  const env = setup(undefined, {
    '../services/api/user-platforms': { userPlatformsService: service },
    '../i18n': { __esModule: true, default: { t: key => key } },
  });
  t.after(() => env.cleanup());
  const store = env.loadStore();
  const old = store.getState().loadUserPlatforms(1, 20, 'old');
  await store.getState().loadUserPlatforms(1, 20, 'new');
  resolveOld({ data: [{ id: 'old' }], total: 1, hasMore: false });
  await old;
  assert.equal(store.getState().userPlatforms[0].id, 'new-1');
  await store.getState().loadMoreUserPlatforms();
  assert.equal(store.getState().userPlatforms[1].id, 'new-2');
  assert.deepEqual(calls.at(-1), { page: 2, search: 'new' });
});

test('a pending page cannot append to a different search or restore a signed-out list', async t => {
  let resolvePage;
  const service = { findAll(page) {
    if (page === 2) return new Promise(resolve => { resolvePage = resolve; });
    return Promise.resolve({ data: [{ id: 'first' }], total: 2, hasMore: true });
  }};
  const env = setup(undefined, {
    '../services/api/user-platforms': { userPlatformsService: service },
    '../i18n': { __esModule: true, default: { t: key => key } },
  });
  t.after(() => env.cleanup());
  const store = env.loadStore();
  await store.getState().loadUserPlatforms();
  const pending = store.getState().loadMoreUserPlatforms();
  await store.getState().loadUserPlatforms(1, 20, 'changed');
  resolvePage({ data: [{ id: 'stale' }], total: 2, hasMore: false });
  await pending;
  assert.equal(store.getState().userPlatforms.length, 1);
  const afterLogout = store.getState().loadMoreUserPlatforms();
  store.getState().resetUserPlatforms();
  resolvePage({ data: [{ id: 'private' }], total: 2, hasMore: false });
  await afterLogout;
  assert.equal(store.getState().userPlatforms.length, 0);
});

test('platform selection includes later pages and creation returns the selected platform', async t => {
  const rows = Array.from({ length: 23 }, (_, index) => ({ id: String(index), name: `Platform ${index}` }));
  const env = setup(undefined, {
    '../services/api/platforms': { platformsService: {
      async findAll(page, limit) { return { platforms: rows.slice((page - 1) * limit, page * limit), total: rows.length }; },
      async create(data) { return { id: 'new-platform', ...data }; },
    } },
    '../i18n': { __esModule: true, default: { t: key => key } },
  });
  t.after(() => env.cleanup());
  const store = env.loadPlatformsStore();
  await store.getState().loadPlatforms();
  assert.equal(store.getState().platforms.length, 23);
  const created = await store.getState().createPlatform({ name: 'New' });
  assert.equal(created.id, 'new-platform');
  assert.equal(store.getState().platforms[0].id, created.id);
});

/** 模拟按创建时间倒序分页的绑定列表接口，rows 可在两次请求之间被“其他设备”修改。 */
function bindingService(rows, calls = []) {
  return {
    async findAll(page, limit) {
      calls.push(page);
      return { data: rows.slice((page - 1) * limit, page * limit), total: rows.length, hasMore: page * limit < rows.length };
    },
  };
}

test('Each binding appears once: a binding added elsewhere before loading more is not shown twice', async t => {
  const rows = Array.from({ length: 25 }, (_, i) => ({ id: String(i) }));
  const env = setup(undefined, {
    '../services/api/user-platforms': { userPlatformsService: bindingService(rows) },
    '../i18n': { __esModule: true, default: { t: key => key } },
  });
  t.after(() => env.cleanup());
  const store = env.loadStore();
  await store.getState().loadUserPlatforms();
  rows.unshift({ id: 'elsewhere' });
  await store.getState().loadMoreUserPlatforms();
  const ids = Array.from(store.getState().userPlatforms, item => item.id);
  assert.equal(new Set(ids).size, ids.length);
  assert.deepEqual(ids, Array.from({ length: 25 }, (_, i) => String(i)));
  assert.equal(store.getState().total, 26);
});

/** 创建一个可手动结束的 promise。 */
function deferred() {
  let resolve;
  const promise = new Promise(res => { resolve = res; });
  return { promise, resolve };
}

/** 加载模拟绑定接口与删除接口的 store，返回服务端数据、请求页记录与 store。 */
function deletableStore(t, count) {
  const calls = [];
  const state = { rows: Array.from({ length: count }, (_, i) => ({ id: String(i) })), hold: null };
  const service = {
    findAll(page, limit) {
      calls.push(page);
      const result = { data: state.rows.slice((page - 1) * limit, page * limit), total: state.rows.length, hasMore: page * limit < state.rows.length };
      if (!state.hold) return Promise.resolve(result);
      const gate = state.hold;
      state.hold = null;
      return gate.promise.then(() => result);
    },
    async delete(id) { state.rows = state.rows.filter(row => row.id !== id); },
  };
  const env = setup(undefined, {
    '../services/api/user-platforms': { userPlatformsService: service },
    '../i18n': { __esModule: true, default: { t: key => key } },
  });
  t.after(() => env.cleanup());
  return { state, calls, store: env.loadStore() };
}

/** 安排并立即提交一条绑定的删除。 */
async function deleteBinding(store, id) {
  store.getState().scheduleDeletion(store.getState().userPlatforms.find(item => item.id === id));
  await store.getState().commitDeletion();
}

test('Each binding appears once: loading more after a deletion returns every remaining row exactly once', async t => {
  const { calls, store } = deletableStore(t, 45);
  await store.getState().loadUserPlatforms();
  await store.getState().loadMoreUserPlatforms();
  await deleteBinding(store, '0');
  await deleteBinding(store, '25');
  while (store.getState().hasMore) await store.getState().loadMoreUserPlatforms();
  const ids = Array.from(store.getState().userPlatforms, item => item.id);
  const expected = Array.from({ length: 45 }, (_, i) => String(i)).filter(id => id !== '0' && id !== '25');
  assert.deepEqual(ids, expected);
  assert.equal(store.getState().total, 43);
  assert.deepEqual(calls, [1, 2, 2, 3]);
});

test('Each binding appears once: a deletion that finishes while more rows load still shifts the next page', async t => {
  const { state, calls, store } = deletableStore(t, 65);
  await store.getState().loadUserPlatforms();
  await store.getState().loadMoreUserPlatforms();
  const gate = deferred();
  state.hold = gate;
  const loading = store.getState().loadMoreUserPlatforms();
  await deleteBinding(store, '1');
  gate.resolve();
  await loading;
  while (store.getState().hasMore) await store.getState().loadMoreUserPlatforms();
  const ids = Array.from(store.getState().userPlatforms, item => item.id);
  assert.deepEqual(ids, Array.from({ length: 65 }, (_, i) => String(i)).filter(id => id !== '1'));
  assert.equal(new Set(ids).size, ids.length);
  assert.deepEqual(calls, [1, 2, 3, 3, 4]);
});

test('Each binding appears once: a failed first page offers no Load more and its retry reloads the first page', async t => {
  const calls = [];
  const rows = Array.from({ length: 25 }, (_, i) => ({ id: String(i) }));
  const service = bindingService(rows, calls);
  const findAll = service.findAll;
  let fail = true;
  service.findAll = async (...args) => {
    if (fail) { calls.push(args[0]); throw new Error('offline'); }
    return findAll(...args);
  };
  const env = setup(undefined, {
    '../services/api/user-platforms': { userPlatformsService: service },
    '../i18n': { __esModule: true, default: { t: key => key } },
  });
  t.after(() => env.cleanup());
  const store = env.loadStore();
  assert.equal(store.getState().hasMore, false);
  assert.equal(store.getState().nextPage, null);
  await store.getState().loadUserPlatforms();
  assert.equal(store.getState().listError, 'errors.loadUserPlatformsFailed');
  assert.equal(store.getState().hasMore, false);
  assert.equal(store.getState().nextPage, null);
  await store.getState().loadMoreUserPlatforms();
  assert.deepEqual(calls, [1]);
  fail = false;
  await store.getState().loadUserPlatforms();
  assert.deepEqual(calls, [1, 1]);
  assert.equal(store.getState().listError, null);
  assert.equal(store.getState().hasMore, true);
  assert.equal(store.getState().nextPage, 2);
  fail = true;
  await store.getState().loadUserPlatforms(1, 20, 'changed');
  assert.equal(store.getState().hasMore, false);
  assert.equal(store.getState().nextPage, null);
  await store.getState().loadMoreUserPlatforms();
  assert.deepEqual(calls, [1, 1, 1]);
});

test('platforms load in pages of 100 in API order, stop at an empty page, and a new platform comes first', async t => {
  const calls = [];
  const rows = Array.from({ length: 230 }, (_, index) => ({ id: String(index), name: `Platform ${index}` }));
  let reportedTotal = rows.length;
  const env = setup(undefined, {
    '../services/api/platforms': { platformsService: {
      async findAll(page, limit) {
        calls.push([page, limit]);
        return { platforms: rows.slice((page - 1) * limit, page * limit), total: reportedTotal };
      },
      async create(data) { return { id: 'new-platform', ...data }; },
    } },
    '../i18n': { __esModule: true, default: { t: key => key } },
  });
  t.after(() => env.cleanup());
  const store = env.loadPlatformsStore();
  await store.getState().loadPlatforms();
  assert.deepEqual(calls, [[1, 100], [2, 100], [3, 100]]);
  assert.deepEqual(Array.from(store.getState().platforms, p => p.id), rows.map(p => p.id));
  calls.length = 0;
  reportedTotal = 500;
  await store.getState().loadPlatforms();
  assert.deepEqual(calls, [[1, 100], [2, 100], [3, 100], [4, 100]]);
  assert.equal(store.getState().platforms.length, 230);
  await store.getState().createPlatform({ name: 'New' });
  assert.deepEqual(Array.from(store.getState().platforms.slice(0, 2), p => p.id), ['new-platform', '0']);
});
