const { test } = require('node:test');
const assert = require('node:assert/strict');
const axios = require('axios');
const { setup, response, signedIn } = require('./auth-harness.cjs');

/** 让指定状态码的平台删除请求失败，其余请求都不应发生。 */
function failDelete(status, calls) {
  return async config => {
    calls.push(`${config.method} ${config.url}`);
    if (config.method !== 'delete') throw new Error(`unexpected ${config.method} ${config.url}`);
    throw new axios.AxiosError('Request failed', 'ERR_BAD_REQUEST', config, null,
      response(config, { message: 'Platform is in use by one or more accounts' }, status));
  };
}

test('deleting a platform in use reports the in-use error and keeps the platform listed', async t => {
  const calls = [];
  const env = setup(failDelete(409, calls));
  t.after(() => env.cleanup());
  signedIn(env);
  const store = env.loadPlatformsStore();
  const platforms = [{ id: 'p1', name: 'GitHub' }, { id: 'p2', name: 'GitLab' }];
  store.setState({ platforms });
  await assert.rejects(() => store.getState().deletePlatform('p1'), error => error.response.status === 409);
  assert.deepEqual(calls, ['delete /platforms/p1']);
  assert.equal(store.getState().error, env.i18n.t('platforms.inUse'));
  assert.equal(store.getState().errorCode, 'inUse');
  assert.equal(store.getState().isLoading, false);
  assert.deepEqual(store.getState().platforms.map(p => p.id), ['p1', 'p2']);
  store.getState().clearError();
  assert.equal(store.getState().errorCode, null);
});

test('other platform deletion failures are not reported as in use', async t => {
  const calls = [];
  const env = setup(failDelete(500, calls));
  t.after(() => env.cleanup());
  signedIn(env);
  const store = env.loadPlatformsStore();
  store.setState({ platforms: [{ id: 'p1', name: 'GitHub' }] });
  await assert.rejects(() => store.getState().deletePlatform('p1'));
  assert.equal(store.getState().errorCode, null);
  assert.notEqual(store.getState().error, env.i18n.t('platforms.inUse'));
  assert.deepEqual(store.getState().platforms.map(p => p.id), ['p1']);
});
