const { test } = require('node:test');
const assert = require('node:assert/strict');
const axios = require('axios');
const { setup, response } = require('./auth-harness.cjs');

/** 构造带响应状态码与服务端消息的请求错误。 */
function httpError(status, message) {
  const config = { method: 'post', url: '/test' };
  return new axios.AxiosError('Request failed', 'ERR_BAD_REQUEST', config, null, response(config, { message }, status));
}

test('Errors are shown where they occur: a duplicate platform created in the binding dialog fails only in that dialog', async t => {
  const existing = [{ id: 'p1', name: 'GitHub' }];
  let loadFails = false;
  const env = setup(undefined, {
    '../services/api/platforms': { platformsService: {
      async findAll() {
        if (loadFails) throw new Error('offline');
        return { platforms: existing, total: existing.length };
      },
      async create() { throw httpError(409, 'Platform already exists'); },
    } },
  });
  t.after(() => env.cleanup());
  const store = env.loadPlatformsStore();
  const { describeApiError } = env.loadModule('services/api/errors.ts');
  await store.getState().loadPlatforms();
  let failure;
  await assert.rejects(() => store.getState().createPlatform({ name: 'GitHub' }), error => { failure = error; return true; });
  assert.deepEqual({ ...describeApiError('createPlatform', failure) }, { key: 'errors.platformExists' });
  assert.equal(store.getState().loadError, null);
  assert.deepEqual(Array.from(store.getState().platforms, p => p.id), ['p1']);

  loadFails = true;
  await store.getState().loadPlatforms();
  assert.equal(store.getState().loadError, env.i18n.t('errors.loadPlatformsFailed'));
  await assert.rejects(() => store.getState().createPlatform({ name: 'GitHub' }));
  assert.equal(store.getState().loadError, env.i18n.t('errors.loadPlatformsFailed'));
  loadFails = false;
  await store.getState().loadPlatforms();
  assert.equal(store.getState().loadError, null);
});

test('Errors are shown where they occur: a load-more error survives code refreshes until retried or dismissed', async t => {
  let pageTwoFails = true;
  let codesFail = false;
  const service = {
    async findAll(page) {
      if (page === 2 && pageTwoFails) throw httpError(503, 'Service unavailable');
      return { data: [{ id: `row-${page}` }], total: 2, hasMore: page === 1 };
    },
    async generateBatchOTP(ids) {
      if (codesFail) throw new Error('offline');
      return { items: ids.map(id => ({ id, token: '123456' })), unavailable: [], serverTime: 0, expiresAt: 30000 };
    },
  };
  let now = 1000;
  const env = setup(undefined, {
    '../services/api/user-platforms': { userPlatformsService: service },
    '../utils/clock': { monotonicNow: () => now, wallNow: () => now },
  });
  t.after(() => env.cleanup());
  const store = env.loadStore();
  await store.getState().loadUserPlatforms();
  await store.getState().loadMoreUserPlatforms();
  assert.equal(store.getState().loadMoreError, env.i18n.t('errors.loadMoreFailed'));
  await store.getState().refreshOTPs(['row-1']);
  assert.equal(store.getState().otpData.get('row-1').token, '123456');
  assert.equal(store.getState().loadMoreError, env.i18n.t('errors.loadMoreFailed'));
  codesFail = true;
  now += 40000;
  await store.getState().refreshOTPs(['row-1'], { force: true });
  assert.equal(store.getState().codesError, env.i18n.t('errors.generateOTPFailed'));
  assert.equal(store.getState().loadMoreError, env.i18n.t('errors.loadMoreFailed'));
  assert.equal(store.getState().listError, null);

  store.getState().dismissLoadMoreError();
  assert.equal(store.getState().loadMoreError, null);
  assert.equal(store.getState().codesError, env.i18n.t('errors.generateOTPFailed'));
  await store.getState().loadMoreUserPlatforms();
  assert.equal(store.getState().loadMoreError, env.i18n.t('errors.loadMoreFailed'));
  pageTwoFails = false;
  await store.getState().loadMoreUserPlatforms();
  assert.equal(store.getState().loadMoreError, null);
  assert.deepEqual(Array.from(store.getState().userPlatforms, item => item.id), ['row-1', 'row-2']);
});

test('creating a binding returns its error to the dialog and deleting an already deleted binding counts as success', async t => {
  const service = {
    async findAll() { return { data: [{ id: 'a' }], total: 1, hasMore: false }; },
    async create() { throw httpError(400, 'Invalid secret'); },
    async delete() { throw httpError(404, 'Not found'); },
  };
  const env = setup(undefined, { '../services/api/user-platforms': { userPlatformsService: service } });
  t.after(() => env.cleanup());
  const store = env.loadStore();
  const { describeApiError } = env.loadModule('services/api/errors.ts');
  await store.getState().loadUserPlatforms();
  let failure;
  await assert.rejects(() => store.getState().createUserPlatform({ platformId: 'p', accountName: 'x', secret: 'y' }),
    error => { failure = error; return true; });
  assert.deepEqual({ ...describeApiError('createBinding', failure) }, { key: 'errors.secretRejected' });
  store.getState().scheduleDeletion(store.getState().userPlatforms[0]);
  await store.getState().commitDeletion();
  const state = store.getState();
  assert.deepEqual([state.listError, state.loadMoreError, state.codesError, state.deleteError], [null, null, null, null]);
  assert.equal(state.isLoading, false);
  assert.deepEqual(Array.from(state.userPlatforms, item => item.id), []);
  assert.equal(state.total, 0);
});
