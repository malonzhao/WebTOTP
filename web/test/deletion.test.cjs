const { test } = require('node:test');
const assert = require('node:assert/strict');
const axios = require('axios');
const { setup, response, settle, signedIn } = require('./auth-harness.cjs');

/** 构造带响应状态码的删除请求错误。 */
function httpError(status) {
  const config = { method: 'delete', url: '/user-platforms/x' };
  return new axios.AxiosError('Request failed', 'ERR_BAD_REQUEST', config, null, response(config, {}, status));
}

/** 创建一个可手动结束的 promise。 */
function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

/** 模拟绑定接口：rows 为服务端数据，deletes 记录删除请求，searches 记录列表请求的搜索词，deleteResult 决定每次删除的结果，matches 决定搜索命中。 */
function bindingService(rows, options = {}) {
  const deletes = [];
  const searches = [];
  const matches = options.matches ?? (() => true);
  const service = {
    deletes,
    searches,
    deleteResult: options.deleteResult ?? (() => Promise.resolve()),
    async findAll(page, limit, search = '') {
      searches.push(search);
      const found = rows.filter(row => matches(row, search));
      return { data: found.slice((page - 1) * limit, page * limit), total: found.length, hasMore: page * limit < found.length };
    },
    delete(id) {
      deletes.push(id);
      return service.deleteResult(id);
    },
  };
  return service;
}

/** 用模拟绑定接口加载 store 并载入第一页。 */
async function loadedStore(t, rows, options) {
  const service = bindingService(rows, options);
  const env = setup(undefined, { '../services/api/user-platforms': { userPlatformsService: service } });
  t.after(() => env.cleanup());
  const store = env.loadStore();
  await store.getState().loadUserPlatforms();
  return { env, store, service };
}

const ids = store => Array.from(store.getState().userPlatforms, item => item.id);
const entry = { expiresIn: 30, serverTime: 0, expiresAt: 30000, localExpiresAt: 0, wallExpiresAt: 0 };

test('scheduling a deletion hides the binding and decrements the count without a request', async t => {
  const { store, service } = await loadedStore(t, [{ id: 'a' }, { id: 'b' }, { id: 'c' }]);
  store.getState().scheduleDeletion(store.getState().userPlatforms[1]);
  assert.deepEqual(ids(store), ['a', 'c']);
  assert.equal(store.getState().total, 2);
  assert.deepEqual({ ...store.getState().pendingDeletion }, { item: { id: 'b' }, index: 1 });
  assert.deepEqual(service.deletes, []);
});

test('undo restores the binding at its position and the count without a request', async t => {
  const { store, service } = await loadedStore(t, [{ id: 'a' }, { id: 'b' }, { id: 'c' }]);
  store.setState({ otpData: new Map([['b', entry]]) });
  store.getState().scheduleDeletion(store.getState().userPlatforms[1]);
  store.getState().undoDeletion();
  assert.deepEqual(ids(store), ['a', 'b', 'c']);
  assert.equal(store.getState().total, 3);
  assert.equal(store.getState().pendingDeletion, null);
  assert.equal(store.getState().otpData.get('b'), entry);
  await store.getState().commitDeletion();
  assert.deepEqual(service.deletes, []);
});

test('undo clamps the position to the current list length', async t => {
  const { store } = await loadedStore(t, [{ id: 'a' }, { id: 'b' }, { id: 'c' }]);
  store.getState().scheduleDeletion(store.getState().userPlatforms[2]);
  store.setState({ userPlatforms: [{ id: 'a' }] });
  store.getState().undoDeletion();
  assert.deepEqual(ids(store), ['a', 'c']);
});

test('committing a deletion sends it and clears the binding code', async t => {
  const { store, service } = await loadedStore(t, [{ id: 'a' }, { id: 'b' }]);
  store.setState({ otpData: new Map([['a', entry], ['b', entry]]) });
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  const commit = store.getState().commitDeletion();
  assert.equal(store.getState().pendingDeletion, null);
  await commit;
  assert.deepEqual(service.deletes, ['a']);
  assert.deepEqual(ids(store), ['b']);
  assert.equal(store.getState().total, 1);
  assert.equal(store.getState().otpData.has('a'), false);
  assert.equal(store.getState().otpData.has('b'), true);
  assert.equal(store.getState().deleteError, null);
});

test('a not-found response counts as a successful deletion', async t => {
  const { store, service } = await loadedStore(t, [{ id: 'a' }, { id: 'b' }], {
    deleteResult: () => Promise.reject(httpError(404)),
  });
  store.setState({ otpData: new Map([['a', entry]]) });
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  await store.getState().commitDeletion();
  assert.deepEqual(service.deletes, ['a']);
  assert.deepEqual(ids(store), ['b']);
  assert.equal(store.getState().total, 1);
  assert.equal(store.getState().otpData.has('a'), false);
  assert.equal(store.getState().deleteError, null);
});

test('a failed deletion restores the binding and sets an error that retry and dismiss clear', async t => {
  const { env, store, service } = await loadedStore(t, [{ id: 'a' }, { id: 'b' }, { id: 'c' }], {
    deleteResult: () => Promise.reject(httpError(500)),
  });
  store.getState().scheduleDeletion(store.getState().userPlatforms[1]);
  await store.getState().commitDeletion();
  assert.deepEqual(ids(store), ['a', 'b', 'c']);
  assert.equal(store.getState().total, 3);
  assert.equal(store.getState().deleteError.message, env.i18n.t('errors.deleteUserPlatformFailed'));
  assert.deepEqual({ ...store.getState().deleteError.item }, { id: 'b' });

  const retry = deferred();
  service.deleteResult = () => retry.promise;
  const retried = store.getState().retryDeletion();
  assert.deepEqual(ids(store), ['a', 'c']);
  assert.equal(store.getState().total, 2);
  assert.equal(store.getState().deleteError, null);
  assert.equal(store.getState().pendingDeletion, null);
  retry.resolve();
  await retried;
  assert.deepEqual(service.deletes, ['b', 'b']);
  assert.deepEqual(ids(store), ['a', 'c']);

  service.deleteResult = () => Promise.reject(httpError(500));
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  await store.getState().commitDeletion();
  assert.notEqual(store.getState().deleteError, null);
  store.getState().dismissDeleteError();
  assert.equal(store.getState().deleteError, null);
  assert.deepEqual(ids(store), ['a', 'c']);
});

test('a failed retry restores the binding and sets the error again', async t => {
  const { store, service } = await loadedStore(t, [{ id: 'a' }, { id: 'b' }], {
    deleteResult: () => Promise.reject(httpError(500)),
  });
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  await store.getState().commitDeletion();
  await store.getState().retryDeletion();
  assert.deepEqual(service.deletes, ['a', 'a']);
  assert.deepEqual(ids(store), ['a', 'b']);
  assert.equal(store.getState().total, 2);
  assert.deepEqual({ ...store.getState().deleteError.item }, { id: 'a' });
});

test('scheduling a binding whose deletion failed clears that error', async t => {
  const { store, service } = await loadedStore(t, [{ id: 'a' }, { id: 'b' }], {
    deleteResult: () => Promise.reject(httpError(500)),
  });
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  await store.getState().commitDeletion();
  store.getState().scheduleDeletion(store.getState().userPlatforms[1]);
  assert.equal(store.getState().deleteError.item.id, 'a');
  store.getState().undoDeletion();
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  assert.equal(store.getState().deleteError, null);
  assert.deepEqual(service.deletes, ['a']);
});

test('a second scheduled deletion commits the first one', async t => {
  const { store, service } = await loadedStore(t, [{ id: 'a' }, { id: 'b' }, { id: 'c' }]);
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  assert.deepEqual(service.deletes, ['a']);
  assert.equal(store.getState().pendingDeletion.item.id, 'b');
  assert.deepEqual(ids(store), ['c']);
  assert.equal(store.getState().total, 1);
  await store.getState().settleDeletion();
  store.getState().undoDeletion();
  assert.deepEqual(ids(store), ['b', 'c']);
  assert.equal(store.getState().total, 2);
  assert.deepEqual(service.deletes, ['a']);
});

test('settleDeletion resolves at once without an in-flight deletion', async t => {
  const { store } = await loadedStore(t, [{ id: 'a' }]);
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  let settled = false;
  await store.getState().settleDeletion().then(() => { settled = true; });
  assert.equal(settled, true);
});

test('settleDeletion waits for an in-flight deletion and resolves after its failure too', async t => {
  const first = deferred();
  const { store, service } = await loadedStore(t, [{ id: 'a' }, { id: 'b' }], {
    deleteResult: () => first.promise,
  });
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  void store.getState().commitDeletion();
  let settled = false;
  const settling = store.getState().settleDeletion().then(() => { settled = true; });
  await settle();
  assert.equal(settled, false);
  first.resolve();
  await settling;
  assert.equal(settled, true);

  const second = deferred();
  service.deleteResult = () => second.promise;
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  void store.getState().commitDeletion();
  settled = false;
  const failing = store.getState().settleDeletion().then(() => { settled = true; }, () => { settled = 'rejected'; });
  await settle();
  assert.equal(settled, false);
  second.reject(httpError(500));
  await failing;
  assert.equal(settled, true);
  assert.equal(store.getState().deleteError.item.id, 'b');
});

test('settleDeletion waits for every in-flight deletion', async t => {
  const requests = new Map();
  const { store } = await loadedStore(t, [{ id: 'a' }, { id: 'b' }], {
    deleteResult: id => { const request = deferred(); requests.set(id, request); return request.promise; },
  });
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  void store.getState().commitDeletion();
  let settled = false;
  const settling = store.getState().settleDeletion().then(() => { settled = true; });
  requests.get('a').resolve();
  await settle();
  assert.equal(settled, false);
  requests.get('b').resolve();
  await settling;
  assert.equal(settled, true);
});

test('list and load-more responses leave out the pending binding and adjust the total', async t => {
  const rows = Array.from({ length: 25 }, (_, i) => ({ id: String(i) }));
  const { store, service } = await loadedStore(t, rows);
  store.getState().scheduleDeletion(store.getState().userPlatforms[3]);
  await store.getState().loadUserPlatforms();
  assert.equal(ids(store).includes('3'), false);
  assert.equal(store.getState().userPlatforms.length, 19);
  assert.equal(store.getState().total, 24);

  store.getState().undoDeletion();
  store.getState().scheduleDeletion({ id: '22' });
  assert.equal(store.getState().total, 25);
  await store.getState().loadMoreUserPlatforms();
  assert.equal(ids(store).includes('22'), false);
  assert.equal(store.getState().userPlatforms.length, 24);
  assert.equal(store.getState().total, 24);
  assert.deepEqual(service.deletes, []);
});

test('resetting the store discards the pending deletion and the deletion error', async t => {
  const { store, service } = await loadedStore(t, [{ id: 'a' }, { id: 'b' }], {
    deleteResult: () => Promise.reject(httpError(500)),
  });
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  await store.getState().commitDeletion();
  store.getState().scheduleDeletion(store.getState().userPlatforms[1]);
  store.getState().resetUserPlatforms();
  assert.equal(store.getState().pendingDeletion, null);
  assert.equal(store.getState().deleteError, null);
  await store.getState().commitDeletion();
  assert.deepEqual(service.deletes, ['a']);
});

test('a deletion that fails after a reset neither restores the binding nor sets an error', async t => {
  const request = deferred();
  const { store } = await loadedStore(t, [{ id: 'a' }], { deleteResult: () => request.promise });
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  const commit = store.getState().commitDeletion();
  store.getState().resetUserPlatforms();
  request.reject(httpError(500));
  await commit;
  assert.deepEqual(ids(store), []);
  assert.equal(store.getState().total, 0);
  assert.equal(store.getState().deleteError, null);
});

test('deleteKeepalive sends a keepalive DELETE with the stored access token', async t => {
  const calls = [];
  const env = setup(undefined, {}, { fetch: (url, init) => { calls.push({ url, init }); return Promise.resolve({ ok: true }); } });
  t.after(() => env.cleanup());
  const { userPlatformsService } = env.loadModule('services/api/user-platforms.ts');
  await userPlatformsService.deleteKeepalive('abc');
  assert.deepEqual(calls, []);
  env.storage.setItem('accessToken', 'stored-access');
  await userPlatformsService.deleteKeepalive('abc');
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, '/api/user-platforms/abc');
  assert.deepEqual(JSON.parse(JSON.stringify(calls[0].init)), {
    method: 'DELETE',
    keepalive: true,
    headers: { Authorization: 'Bearer stored-access' },
  });
});

test('deleteKeepalive reports a rejected request without rejecting', async t => {
  const reports = [];
  const failure = new TypeError('Failed to fetch');
  const env = setup(undefined, {
    '../../utils/report-error': { reportError: (context, error) => reports.push({ context, error }) },
  }, { fetch: () => Promise.reject(failure) });
  t.after(() => env.cleanup());
  env.storage.setItem('accessToken', 'stored-access');
  const { userPlatformsService } = env.loadModule('services/api/user-platforms.ts');
  await userPlatformsService.deleteKeepalive('abc');
  assert.equal(reports.length, 1);
  assert.equal(reports[0].error, failure);
});

test('deleteKeepalive reports a failed status other than not found without rejecting', async t => {
  const reports = [];
  let status = 500;
  const env = setup(undefined, {
    '../../utils/report-error': { reportError: (context, error) => reports.push({ context, error }) },
  }, { fetch: () => Promise.resolve({ ok: status >= 200 && status < 300, status }) });
  t.after(() => env.cleanup());
  env.storage.setItem('accessToken', 'stored-access');
  const { userPlatformsService } = env.loadModule('services/api/user-platforms.ts');
  await userPlatformsService.deleteKeepalive('abc');
  assert.equal(reports.length, 1);
  assert.match(reports[0].context, /abc/);
  assert.match(reports[0].context, /500/);
  assert.match(reports[0].error.message, /500/);
  status = 404;
  await userPlatformsService.deleteKeepalive('abc');
  status = 204;
  await userPlatformsService.deleteKeepalive('abc');
  assert.equal(reports.length, 1);
});

test('a list response that left before the deletion took effect does not bring the binding back', async t => {
  const request = deferred();
  const rows = [{ id: 'a' }, { id: 'b' }];
  const { store, service } = await loadedStore(t, rows, { deleteResult: () => request.promise });
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  const commit = store.getState().commitDeletion();
  const findAll = service.findAll;
  const stale = deferred();
  service.findAll = async (...args) => {
    const result = await findAll(...args);
    await stale.promise;
    return result;
  };
  const reload = store.getState().loadUserPlatforms();
  rows.shift();
  request.resolve();
  await commit;
  stale.resolve();
  await reload;
  assert.deepEqual(ids(store), ['b']);
  assert.equal(store.getState().total, 1);
});

test('a deleted binding returned again by a stale page is neither shown nor double counted when loading more', async t => {
  const request = deferred();
  const rows = Array.from({ length: 12 }, (_, i) => ({ id: String(i) }));
  const service = bindingService(rows, { deleteResult: () => request.promise });
  const env = setup(undefined, { '../services/api/user-platforms': { userPlatformsService: service } });
  t.after(() => env.cleanup());
  const store = env.loadStore();
  await store.getState().loadUserPlatforms(1, 5);
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  const commit = store.getState().commitDeletion();
  const findAll = service.findAll;
  const stale = deferred();
  service.findAll = async (...args) => {
    service.findAll = findAll;
    const result = await findAll(...args);
    await stale.promise;
    return result;
  };
  const reload = store.getState().loadUserPlatforms(1, 5);
  rows.shift();
  request.resolve();
  await commit;
  stale.resolve();
  await reload;
  assert.deepEqual(ids(store), ['1', '2', '3', '4']);
  assert.equal(store.getState().total, 11);
  while (store.getState().hasMore) await store.getState().loadMoreUserPlatforms(5);
  assert.deepEqual(ids(store), Array.from({ length: 11 }, (_, i) => String(i + 1)));
  assert.equal(store.getState().total, 11);
});

/** 按 id 前缀匹配搜索词的模拟搜索。 */
const byPrefix = (row, search) => row.id.startsWith(search);

test('undo after the search changed reloads the current search instead of inserting the binding', async t => {
  const { store, service } = await loadedStore(t, [{ id: 'a1' }, { id: 'a2' }, { id: 'b1' }], { matches: byPrefix });
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  await store.getState().loadUserPlatforms(1, 20, 'b');
  assert.deepEqual(ids(store), ['b1']);
  store.getState().undoDeletion();
  assert.deepEqual(ids(store), ['b1']);
  assert.equal(store.getState().total, 1);
  assert.equal(store.getState().pendingDeletion, null);
  await settle();
  assert.deepEqual(service.searches, ['', 'b', 'b']);
  assert.deepEqual(ids(store), ['b1']);
  assert.equal(store.getState().total, 1);

  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  await store.getState().loadUserPlatforms(1, 20, '');
  assert.deepEqual(ids(store), ['a1', 'a2']);
  store.getState().undoDeletion();
  await settle();
  assert.deepEqual(ids(store), ['a1', 'a2', 'b1']);
  assert.equal(store.getState().total, 3);
  assert.deepEqual(service.deletes, []);
});

test('a failed deletion or retry after the search changed reloads instead of inserting the binding', async t => {
  const request = deferred();
  const { store, service } = await loadedStore(t, [{ id: 'a1' }, { id: 'b1' }], {
    matches: byPrefix,
    deleteResult: () => request.promise,
  });
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  const commit = store.getState().commitDeletion();
  await store.getState().loadUserPlatforms(1, 20, 'b');
  request.reject(httpError(500));
  await commit;
  assert.deepEqual(ids(store), ['b1']);
  assert.equal(store.getState().total, 1);
  assert.equal(store.getState().deleteError.item.id, 'a1');
  await settle();
  assert.deepEqual(service.searches, ['', 'b', 'b']);
  assert.deepEqual(ids(store), ['b1']);

  service.deleteResult = () => Promise.reject(httpError(500));
  await store.getState().retryDeletion();
  assert.deepEqual(service.deletes, ['a1', 'a1']);
  assert.deepEqual(ids(store), ['b1']);
  assert.equal(store.getState().total, 1);
  assert.equal(store.getState().deleteError.item.id, 'a1');

  const retry = deferred();
  service.deleteResult = () => retry.promise;
  await store.getState().loadUserPlatforms(1, 20, '');
  const retried = store.getState().retryDeletion();
  assert.deepEqual(ids(store), ['b1']);
  await store.getState().loadUserPlatforms(1, 20, 'b');
  retry.reject(httpError(500));
  await retried;
  await settle();
  assert.deepEqual(ids(store), ['b1']);
  assert.equal(store.getState().total, 1);
  assert.equal(service.searches.at(-1), 'b');
});

test('a binding that was not in the list is still deleted but undo and failure insert nothing', async t => {
  const { store, service } = await loadedStore(t, [{ id: 'a' }, { id: 'b' }], {
    deleteResult: () => Promise.reject(httpError(500)),
  });
  store.getState().scheduleDeletion({ id: 'z' });
  assert.deepEqual(ids(store), ['a', 'b']);
  assert.equal(store.getState().total, 2);
  assert.equal(store.getState().pendingDeletion.index, -1);
  store.getState().undoDeletion();
  await settle();
  assert.deepEqual(ids(store), ['a', 'b']);
  assert.equal(store.getState().total, 2);

  store.getState().scheduleDeletion({ id: 'z' });
  await store.getState().commitDeletion();
  await settle();
  assert.deepEqual(service.deletes, ['z']);
  assert.deepEqual(ids(store), ['a', 'b']);
  assert.equal(store.getState().total, 2);
  assert.equal(store.getState().deleteError.item.id, 'z');
  assert.deepEqual(service.searches, ['']);
});

test('a list reload during an in-flight deletion does not keep the deleted binding', async t => {
  const request = deferred();
  const rows = [{ id: 'a' }, { id: 'b' }];
  const { store } = await loadedStore(t, rows, { deleteResult: () => request.promise });
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  const commit = store.getState().commitDeletion();
  await store.getState().loadUserPlatforms();
  assert.deepEqual(ids(store), ['a', 'b']);
  rows.shift();
  request.resolve();
  await commit;
  assert.deepEqual(ids(store), ['b']);
  assert.equal(store.getState().total, 1);
});

/** 用模拟绑定接口与登出接口建立已登录环境并载入第一页，keepalives 记录每次 deleteKeepalive 调用时的绑定 id 与仍存储的 access token。 */
async function signedInStore(t, rows, mocks = {}) {
  const service = bindingService(rows);
  const keepalives = [];
  service.deleteKeepalive = id => {
    keepalives.push({ id, accessToken: env.storage.getItem('accessToken') });
    return Promise.resolve();
  };
  const env = setup(config => Promise.resolve(response(config, null)), {
    '../services/api/user-platforms': { userPlatformsService: service },
    ...mocks,
  });
  t.after(() => env.cleanup());
  signedIn(env);
  const store = env.loadStore();
  await store.getState().loadUserPlatforms();
  return { env, store, service, keepalives };
}

test('logging out with a pending deletion sends it by keepalive before the tokens are cleared', async t => {
  const { env, store, service, keepalives } = await signedInStore(t, [{ id: 'a' }, { id: 'b' }]);
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  await env.useAuthStore.getState().logout();
  assert.deepEqual(keepalives, [{ id: 'a', accessToken: 'old-access' }]);
  assert.equal(env.storage.getItem('accessToken'), null);
  assert.equal(env.useAuthStore.getState().isAuthenticated, false);
  assert.equal(store.getState().pendingDeletion, null);
  assert.deepEqual(service.deletes, []);
});

test('logging out without a pending deletion sends no keepalive deletion', async t => {
  const { env, keepalives } = await signedInStore(t, [{ id: 'a' }]);
  await env.useAuthStore.getState().logout();
  assert.deepEqual(keepalives, []);
  assert.equal(env.useAuthStore.getState().isAuthenticated, false);
});

test('an expired session discards a pending deletion without sending it', async t => {
  const { env, store, keepalives } = await signedInStore(t, [{ id: 'a' }]);
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  env.useAuthStore.getState().handleTokenExpired();
  assert.deepEqual(keepalives, []);
});

test('a failing before-logout hook is reported and logout still completes', async t => {
  const reports = [];
  const failure = new Error('hook failed');
  const { env } = await signedInStore(t, [{ id: 'a' }], {
    '../utils/report-error': { reportError: (context, error) => reports.push({ context, error }) },
  });
  env.loadModule('stores/logout-hook.ts').setBeforeLogout(() => { throw failure; });
  await env.useAuthStore.getState().logout();
  assert.equal(env.useAuthStore.getState().isAuthenticated, false);
  assert.equal(env.useAuthStore.getState().endReason, 'signedOut');
  assert.equal(env.storage.getItem('accessToken'), null);
  assert.equal(reports.some(report => report.error === failure), true);
});

test('a shown binding keeps its plaintext through undo and drops it once the deletion is sent', async t => {
  const { env, store } = await loadedStore(t, [{ id: 'a' }, { id: 'b' }]);
  const privacy = env.loadModule('stores/privacy.store.ts').usePrivacyStore;
  const card = { accountName: 'x', cardDeadline: Date.now() + 60000, expiresAt: 0 };
  privacy.getState().reveal('b', card);
  store.getState().scheduleDeletion(store.getState().userPlatforms[1]);
  assert.equal(privacy.getState().plain.get('b')?.accountName, 'x');
  store.getState().undoDeletion();
  assert.deepEqual(ids(store), ['a', 'b']);
  assert.equal(privacy.getState().revealed.has('b'), true);
  store.getState().scheduleDeletion(store.getState().userPlatforms[1]);
  await store.getState().commitDeletion();
  assert.equal(privacy.getState().revealed.has('b'), false);
  assert.equal(privacy.getState().plain.has('b'), false);
});
