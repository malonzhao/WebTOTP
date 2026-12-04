const { test } = require('node:test');
const assert = require('node:assert/strict');
const axios = require('axios');
const { setup, response, reject, signedIn } = require('./auth-harness.cjs');

function environment(t, adapter) {
  const env = setup(adapter);
  t.after(() => env.cleanup());
  return env;
}

test('failed refresh clears both token storage and persisted login state without navigation', async t => {
  let requests = 0;
  const env = environment(t, async config => { requests++; return reject(config); });
  signedIn(env);
  await assert.rejects(() => env.api.get('/user-platforms'));
  assert.equal(requests, 2);
  assert.equal(env.storage.getItem('accessToken'), null);
  assert.equal(env.storage.getItem('refreshToken'), null);
  assert.equal(env.useAuthStore.getState().isAuthenticated, false);
  assert.equal(JSON.parse(env.storage.getItem('auth-storage')).state.isAuthenticated, false);
});

test('successful refresh retries and synchronizes the persisted tokens', async t => {
  let requests = 0;
  const env = environment(t, async config => {
    requests++;
    if (config.url === '/auth/refresh') return response(config, { accessToken: 'new-access', refreshToken: 'new-refresh' });
    if (config.headers.Authorization === 'Bearer old-access') return reject(config);
    return response(config, { ok: true });
  });
  signedIn(env);
  assert.equal((await env.api.get('/user-platforms')).ok, true);
  assert.equal(requests, 3);
  assert.equal(env.useAuthStore.getState().tokens.accessToken, 'new-access');
  assert.equal(JSON.parse(env.storage.getItem('auth-storage')).state.tokens.refreshToken, 'new-refresh');
});

test('startup callers share a pending profile validation', async t => {
  let release;
  let requests = 0;
  const env = environment(t, config => new Promise(resolve => {
    requests++;
    release = () => resolve(response(config, { id: '1' }));
  }));
  signedIn(env);
  const first = env.initializeAuthState();
  const second = env.initializeAuthState();
  assert.equal(first, second);
  let finished = false;
  second.then(() => { finished = true; });
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(finished, false);
  assert.equal(requests, 1);
  release();
  await Promise.all([first, second]);
  assert.equal(env.useAuthStore.getState().user.id, '1');
  await env.initializeAuthState();
  assert.equal(requests, 1);
});

test('missing or partial tokens clear stale persisted authentication', async t => {
  const env = environment(t, async () => { throw new Error('Unexpected request'); });
  signedIn(env);
  env.storage.removeItem('refreshToken');
  await env.initializeAuthState();
  assert.equal(env.useAuthStore.getState().isAuthenticated, false);
  assert.equal(env.useAuthStore.getState().tokens, null);
  assert.equal(env.storage.getItem('accessToken'), null);
});

test('startup retains tokens refreshed by the profile request', async t => {
  const env = environment(t, async config => {
    if (config.url === '/auth/refresh') return response(config, { accessToken: 'new-access', refreshToken: 'new-refresh' });
    if (config.headers.Authorization === 'Bearer old-access') return reject(config);
    return response(config, { id: '1' });
  });
  signedIn(env);
  await env.initializeAuthState();
  assert.equal(env.useAuthStore.getState().tokens.accessToken, env.storage.getItem('accessToken'));
  assert.equal(env.useAuthStore.getState().tokens.refreshToken, 'new-refresh');
});

test('a second 401 logs out without another refresh', async t => {
  let requests = 0;
  const env = environment(t, async config => {
    requests++;
    if (config.url === '/auth/refresh') return response(config, { accessToken: 'new-access', refreshToken: 'new-refresh' });
    return reject(config);
  });
  signedIn(env);
  await assert.rejects(() => env.api.get('/user-platforms'));
  assert.equal(requests, 3);
  assert.equal(env.useAuthStore.getState().isAuthenticated, false);
  assert.equal(env.storage.getItem('refreshToken'), null);
});

test('a retried server error does not log out a valid session', async t => {
  const env = environment(t, async config => {
    if (config.url === '/auth/refresh') return response(config, { accessToken: 'new-access', refreshToken: 'new-refresh' });
    return reject(config, config.headers.Authorization === 'Bearer old-access' ? 401 : 500);
  });
  signedIn(env);
  await assert.rejects(() => env.api.get('/user-platforms'));
  assert.equal(env.useAuthStore.getState().isAuthenticated, true);
});

test('concurrent unauthorized requests share one token refresh', async t => {
  let refreshes = 0;
  const env = environment(t, async config => {
    if (config.url === '/auth/refresh') {
      refreshes++;
      await new Promise(resolve => setImmediate(resolve));
      return response(config, { accessToken: 'new-access', refreshToken: 'new-refresh' });
    }
    if (config.headers.Authorization === 'Bearer old-access') return reject(config);
    return response(config, { ok: true });
  });
  signedIn(env);
  await Promise.all([env.api.get('/users/profile'), env.api.get('/user-platforms')]);
  assert.equal(refreshes, 1);
  assert.equal(env.useAuthStore.getState().isAuthenticated, true);
});

test('invalid login credentials do not trigger token refresh', async t => {
  let requests = 0;
  const env = environment(t, async config => { requests++; return reject(config); });
  await assert.rejects(() => env.api.post('/auth/login', { username: 'invalid' }));
  assert.equal(requests, 1);
});

test('a password change keeps the session with the returned tokens', async t => {
  const authorizations = [];
  const env = environment(t, async config => {
    authorizations.push([config.url, config.headers.Authorization]);
    if (config.url === '/users/password') {
      return response(config, { message: 'Password updated', accessToken: 'new-access', refreshToken: 'new-refresh' });
    }
    return response(config, { ok: true });
  });
  signedIn(env);
  await env.useAuthStore.getState().updatePassword({ currentPassword: 'old', newPassword: 'new', confirmPassword: 'new' });
  const state = env.useAuthStore.getState();
  assert.equal(state.isAuthenticated, true);
  assert.equal(state.updatePasswordSuccess, true);
  assert.equal(state.tokens.accessToken, 'new-access');
  assert.equal(state.tokens.refreshToken, 'new-refresh');
  assert.equal(env.storage.getItem('accessToken'), 'new-access');
  assert.equal(env.storage.getItem('refreshToken'), 'new-refresh');
  const persisted = JSON.parse(env.storage.getItem('auth-storage')).state;
  assert.equal(persisted.isAuthenticated, true);
  assert.deepEqual(persisted.tokens, { accessToken: 'new-access', refreshToken: 'new-refresh' });
  assert.equal((await env.api.get('/user-platforms')).ok, true);
  assert.deepEqual(authorizations, [
    ['/users/password', 'Bearer old-access'],
    ['/user-platforms', 'Bearer new-access'],
  ]);
});

/** 构造一个登录 429 响应的 adapter，headers 原样作为响应头返回。 */
function throttled(headers) {
  return async config => {
    throw new axios.AxiosError('Request failed', 'ERR_BAD_REQUEST', config, null,
      { config, data: { message: 'Too many requests' }, status: 429, statusText: 'test', headers });
  };
}

test('a throttled login shows the wait in seconds', async t => {
  const env = environment(t, throttled({ 'retry-after': '30' }));
  const store = env.useAuthStore;
  await assert.rejects(() => store.getState().login({ username: 'admin', password: 'password1' }));
  assert.equal(store.getState().error, 'Too many login attempts. Please try again in 30 seconds.');
  assert.equal(store.getState().isLoading, false);
  await env.i18n.changeLanguage('zh-CN');
  await assert.rejects(() => store.getState().login({ username: 'admin', password: 'password1' }));
  assert.equal(store.getState().error, '登录尝试次数过多，请在30秒钟后重试。');
});

test('a throttled login of a minute or more shows rounded-up minutes', async t => {
  for (const [retryAfter, wait] of [['120', '2 minutes'], ['61', '2 minutes'], ['60', '1 minute']]) {
    const env = environment(t, throttled({ 'Retry-After': retryAfter }));
    await assert.rejects(() => env.useAuthStore.getState().login({ username: 'admin', password: 'password1' }));
    assert.equal(env.useAuthStore.getState().error, `Too many login attempts. Please try again in ${wait}.`);
    env.cleanup();
  }
});

test('a throttled login without a valid Retry-After falls back to the server message', async t => {
  for (const headers of [{}, { 'retry-after': 'Wed, 21 Oct 2026 07:28:00 GMT' }, { 'retry-after': '-5' }, { 'retry-after': '1.5' }]) {
    const env = environment(t, throttled(headers));
    await assert.rejects(() => env.useAuthStore.getState().login({ username: 'admin', password: 'password1' }));
    assert.equal(env.useAuthStore.getState().error, 'Too many requests');
    env.cleanup();
  }
});
