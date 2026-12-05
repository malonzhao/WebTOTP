const { test } = require('node:test');
const assert = require('node:assert/strict');
const axios = require('axios');
const { setup, createStorageArea, settle, response, reject, signedIn } = require('./auth-harness.cjs');

function environment(t, adapter) {
  const env = setup(adapter);
  t.after(() => env.cleanup());
  return env;
}

test('a refresh rejected with 401 ends the session and clears persisted login state without navigation', async t => {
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

test('a refresh rejected with no newer tokens from another tab ends the session after the wait', async t => {
  let refreshes = 0;
  const env = environment(t, async config => {
    if (config.url === '/auth/refresh') refreshes++;
    return reject(config);
  });
  Object.assign(env.refreshRaceTiming, { waitMs: 200, pollMs: 10 });
  signedIn(env);
  const request = assert.rejects(() => env.api.get('/user-platforms'), error => error.response?.status === 401);
  while (refreshes === 0) await new Promise(resolve => setImmediate(resolve));
  await settle();
  assert.equal(env.storage.getItem('refreshToken'), 'old-refresh');
  assert.equal(env.useAuthStore.getState().isAuthenticated, true);
  await request;
  assert.equal(env.storage.getItem('refreshToken'), null);
  assert.equal(env.useAuthStore.getState().isAuthenticated, false);
});

test('startup keeps the session when the profile is rejected again after a successful refresh and signs in after a retry', async t => {
  let rejecting = true;
  const env = environment(t, async config => {
    if (config.url === '/auth/refresh') return response(config, { accessToken: 'new-access', refreshToken: 'new-refresh' });
    if (rejecting) return reject(config);
    return response(config, { id: '1' });
  });
  signedIn(env);
  await env.initializeAuthState();
  let state = env.useAuthStore.getState();
  assert.equal(state.unavailable, true);
  assert.equal(state.tokens.refreshToken, 'new-refresh');
  assert.equal(env.storage.getItem('refreshToken'), 'new-refresh');
  rejecting = false;
  await env.initializeAuthState();
  state = env.useAuthStore.getState();
  assert.equal(state.unavailable, false);
  assert.equal(state.isAuthenticated, true);
  assert.equal(state.user.id, '1');
});

test('a missing refresh token ends the session', async t => {
  let requests = 0;
  const env = environment(t, async config => { requests++; return reject(config); });
  signedIn(env);
  env.storage.removeItem('refreshToken');
  await assert.rejects(() => env.api.get('/user-platforms'), /No refresh token available/);
  assert.equal(requests, 1);
  assert.equal(env.useAuthStore.getState().isAuthenticated, false);
  assert.equal(env.storage.getItem('accessToken'), null);
});

test('a second 401 after a successful refresh is returned to the caller and keeps the session', async t => {
  let requests = 0;
  const env = environment(t, async config => {
    requests++;
    if (config.url === '/auth/refresh') return response(config, { accessToken: 'new-access', refreshToken: 'new-refresh' });
    return reject(config);
  });
  signedIn(env);
  await assert.rejects(() => env.api.get('/user-platforms'), error => error.response?.status === 401);
  assert.equal(requests, 3);
  assert.equal(env.useAuthStore.getState().isAuthenticated, true);
  assert.equal(env.useAuthStore.getState().tokens.refreshToken, 'new-refresh');
  assert.equal(env.storage.getItem('refreshToken'), 'new-refresh');
});

test('a wrong current password is reported to the settings dialog and keeps the session', async t => {
  const env = environment(t, async config => {
    if (config.url === '/auth/refresh') return response(config, { accessToken: 'new-access', refreshToken: 'new-refresh' });
    if (config.url === '/users/password') {
      throw new axios.AxiosError('Request failed', 'ERR_BAD_REQUEST', config, null,
        response(config, { message: 'invalid credentials' }, 401));
    }
    return response(config, { ok: true });
  });
  signedIn(env);
  await assert.rejects(() => env.useAuthStore.getState().updatePassword({ currentPassword: 'wrong', newPassword: 'Newpass1!', confirmPassword: 'Newpass1!' }));
  const state = env.useAuthStore.getState();
  assert.equal(state.currentPasswordError, 'Current password is incorrect.');
  assert.equal(state.updatePasswordError, null);
  assert.equal(state.isAuthenticated, true);
  assert.equal(env.storage.getItem('accessToken'), 'new-access');
});

/** 依次产生无响应、超时与 503 三种暂时性失败。 */
const transientFailures = [
  ['network error', config => { throw new axios.AxiosError('Network Error', 'ERR_NETWORK', config, {}); }],
  ['timeout', config => { throw new axios.AxiosError('timeout of 10000ms exceeded', 'ECONNABORTED', config, {}); }],
  ['503', config => reject(config, 503)],
];

test('network errors, timeouts, and 503 during a refresh keep the session', async () => {
  for (const [label, fail] of transientFailures) {
    const env = setup(async config => (config.url === '/auth/refresh' ? fail(config) : reject(config)));
    signedIn(env);
    await assert.rejects(() => env.api.get('/user-platforms'), error => error.name === 'ServerUnavailableError', label);
    assert.equal(env.useAuthStore.getState().isAuthenticated, true, label);
    assert.equal(env.useAuthStore.getState().tokens.refreshToken, 'old-refresh', label);
    assert.equal(env.storage.getItem('accessToken'), 'old-access', label);
    assert.equal(env.storage.getItem('refreshToken'), 'old-refresh', label);
    env.cleanup();
  }
});

test('startup with an unreachable server keeps the session and signs in after a successful retry', async () => {
  for (const [label, fail, failRefresh] of [
    ...transientFailures.map(([label, fail]) => [`profile ${label}`, fail, false]),
    ...transientFailures.map(([label, fail]) => [`refresh ${label}`, fail, true]),
  ]) {
    let down = true;
    let profiles = 0;
    const env = setup(async config => {
      if (config.url === '/auth/refresh') {
        if (down) return fail(config);
        return response(config, { accessToken: 'new-access', refreshToken: 'new-refresh' });
      }
      profiles++;
      if (down) return failRefresh ? reject(config) : fail(config);
      return response(config, { id: '1' });
    });
    signedIn(env);
    await env.initializeAuthState();
    let state = env.useAuthStore.getState();
    assert.equal(state.unavailable, true, label);
    assert.equal(state.tokens.accessToken, 'old-access', label);
    assert.equal(state.tokens.refreshToken, 'old-refresh', label);
    assert.equal(env.storage.getItem('refreshToken'), 'old-refresh', label);
    down = false;
    await env.initializeAuthState();
    state = env.useAuthStore.getState();
    assert.equal(state.unavailable, false, label);
    assert.equal(state.isAuthenticated, true, label);
    assert.equal(state.user.id, '1', label);
    const before = profiles;
    await env.initializeAuthState();
    assert.equal(profiles, before, label);
    env.cleanup();
  }
});

test('signing in loads the profile before authentication and keeps the bindings list when the profile loads again', async t => {
  let profiles = 0;
  const env = environment(t, async config => {
    if (config.url === '/auth/login') return response(config, { accessToken: 'access', refreshToken: 'refresh' });
    if (config.url === '/users/profile') {
      profiles++;
      return response(config, { id: '1', username: 'admin' });
    }
    return response(config, { data: [], total: 0, hasMore: false });
  });
  const bindings = env.loadStore();
  const unsubscribe = env.loadModule('stores/session-reset.ts').registerSessionReset();
  t.after(unsubscribe);
  const authenticatedUsers = [];
  t.after(env.useAuthStore.subscribe((state, previous) => {
    if (state.isAuthenticated && !previous.isAuthenticated) authenticatedUsers.push(state.user?.id ?? null);
  }));
  await env.useAuthStore.getState().login({ username: 'admin', password: 'secret' });
  assert.deepEqual(authenticatedUsers, ['1']);
  bindings.setState({ userPlatforms: [{ id: 'a' }], total: 1, hasMore: true, nextPage: 2 });
  await env.useAuthStore.getState().loadCurrentUser();
  env.useAuthStore.setState({ user: { id: '1', username: 'renamed' } });
  assert.equal(profiles, 1);
  assert.deepEqual(bindings.getState().userPlatforms, [{ id: 'a' }]);
  assert.equal(bindings.getState().nextPage, 2);
});

test('the bindings list resets only when the session ends or a different user signs in', t => {
  const env = environment(t, async () => { throw new Error('Unexpected request'); });
  const { sessionChangedUser } = env.loadModule('stores/session-reset.ts');
  const session = (isAuthenticated, id) => ({ isAuthenticated, user: id === null ? null : { id } });
  assert.equal(sessionChangedUser(session(true, '1'), session(true, null)), false);
  assert.equal(sessionChangedUser(session(true, '1'), session(false, null)), false);
  assert.equal(sessionChangedUser(session(true, '1'), session(true, '1')), false);
  assert.equal(sessionChangedUser(session(true, '2'), session(true, '1')), true);
  assert.equal(sessionChangedUser(session(false, null), session(true, '1')), true);
});

test('a failed login logs only the method, path, and status', async t => {
  const entries = [];
  const capture = (...args) => entries.push(args);
  const env = setup(async config => {
    throw new axios.AxiosError('Request failed', 'ERR_BAD_REQUEST', config, null,
      response(config, { message: 'Invalid credentials', echo: config.data }, 401));
  }, {}, { console: { log: capture, warn: capture, error: capture } });
  t.after(() => env.cleanup());
  env.storage.setItem('accessToken', 'stale-access-token');
  await assert.rejects(() => env.useAuthStore.getState().login({ username: 'admin', password: 'hunter2-secret' }));
  assert.equal(entries.length, 1);
  assert.deepEqual(JSON.parse(JSON.stringify(entries[0])),
    ['Login request failed', { name: 'AxiosError', method: 'POST', path: '/auth/login', status: 401 }]);
  const logged = JSON.stringify(entries);
  for (const secret of ['hunter2-secret', 'stale-access-token', 'Bearer', 'Invalid credentials']) {
    assert.equal(logged.includes(secret), false, secret);
  }
});

test('signing in does not authenticate when the session ends while the profile loads', async t => {
  const env = environment(t, async config => {
    if (config.url === '/auth/login') return response(config, { accessToken: 'access', refreshToken: 'refresh' });
    return reject(config);
  });
  await assert.rejects(() => env.useAuthStore.getState().login({ username: 'admin', password: 'secret' }), /Session ended while signing in/);
  const state = env.useAuthStore.getState();
  assert.equal(state.isAuthenticated, false);
  assert.equal(state.isLoading, false);
  assert.equal(env.storage.getItem('accessToken'), null);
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

test('reopening the settings dialog clears success and error messages', async t => {
  const env = environment(t, async config => {
    if (config.url === '/users/username') return response(config, {});
    return reject(config, 400);
  });
  signedIn(env);
  const store = env.useAuthStore;
  await store.getState().updateUsername({ username: 'alice' });
  await assert.rejects(() => store.getState().updatePassword({ currentPassword: 'a', newPassword: 'b', confirmPassword: 'b' }));
  assert.equal(store.getState().updateUsernameSuccess, true);
  assert.notEqual(store.getState().updatePasswordError, null);
  store.getState().resetSettingsDialog();
  const state = store.getState();
  assert.equal(state.updateUsernameSuccess, false);
  assert.equal(state.updateUsernameError, null);
  assert.equal(state.updatePasswordSuccess, false);
  assert.equal(state.updatePasswordError, null);
  assert.equal(state.currentPasswordError, null);
});

test('a second submit while a request is pending sends no second PATCH', async t => {
  let release;
  const patches = [];
  const env = environment(t, config => new Promise(resolve => {
    patches.push(config.url);
    release = () => resolve(response(config, {}));
  }));
  signedIn(env);
  const { updateUsername, updatePassword } = env.useAuthStore.getState();
  const first = updateUsername({ username: 'alice' });
  await updateUsername({ username: 'alice' });
  assert.deepEqual(patches, ['/users/username']);
  release();
  await first;
  const pendingPassword = updatePassword({ currentPassword: 'a', newPassword: 'b', confirmPassword: 'b' });
  await updatePassword({ currentPassword: 'a', newPassword: 'b', confirmPassword: 'b' });
  assert.deepEqual(patches, ['/users/username', '/users/password']);
  release();
  await pendingPassword;
});

test('submitting again after success sends no request until the dialog is reopened', async t => {
  let requests = 0;
  const env = environment(t, async config => { requests++; return response(config, {}); });
  signedIn(env);
  const store = env.useAuthStore;
  await store.getState().updateUsername({ username: 'alice' });
  await store.getState().updateUsername({ username: 'bob' });
  assert.equal(requests, 1);
  assert.equal(store.getState().user?.username ?? 'alice', 'alice');
  store.getState().resetSettingsDialog();
  await store.getState().updateUsername({ username: 'bob' });
  assert.equal(requests, 2);
});

test('a request sent before the settings dialog was reopened shows no result in the reopened dialog', async t => {
  const pending = [];
  const env = environment(t, config => new Promise(resolve => {
    pending.push(() => resolve(config.url === '/users/password'
      ? response(config, { accessToken: 'new-access', refreshToken: 'new-refresh' })
      : response(config, {})));
  }));
  signedIn(env);
  const store = env.useAuthStore;
  const username = store.getState().updateUsername({ username: 'alice' });
  const password = store.getState().updatePassword({ currentPassword: 'a', newPassword: 'b', confirmPassword: 'b' });
  while (pending.length < 2) await new Promise(resolve => setImmediate(resolve));
  store.getState().resetSettingsDialog();
  pending.forEach(release => release());
  await Promise.all([username, password]);
  const state = store.getState();
  assert.equal(state.updateUsernameSuccess, false);
  assert.equal(state.updatePasswordSuccess, false);
  assert.equal(state.updateUsernameLoading, false);
  assert.equal(state.updatePasswordLoading, false);
  assert.equal(state.tokens.refreshToken, 'new-refresh');
  assert.equal(env.storage.getItem('refreshToken'), 'new-refresh');
});

test('Ending a session is visible: a refresh rejected with 401 records the expired reason in the store and in storage', async t => {
  const env = environment(t, async config => reject(config));
  signedIn(env);
  await assert.rejects(() => env.api.get('/user-platforms'));
  assert.equal(env.useAuthStore.getState().isAuthenticated, false);
  assert.equal(env.useAuthStore.getState().endReason, 'expired');
  assert.equal(env.storage.getItem('authEndReason'), 'expired');
});

test('a missing refresh token records the expired reason', async t => {
  const env = environment(t, async config => reject(config));
  signedIn(env);
  env.storage.removeItem('refreshToken');
  await assert.rejects(() => env.api.get('/user-platforms'), /No refresh token available/);
  assert.equal(env.useAuthStore.getState().endReason, 'expired');
  assert.equal(env.storage.getItem('authEndReason'), 'expired');
});

test('Ending a session is visible: signing out while the server is slow shows the login page at once and sends the stored refresh token', async t => {
  const logouts = [];
  let finish;
  const env = environment(t, config => new Promise((resolve, fail) => {
    logouts.push({ url: config.url, timeout: config.timeout, body: JSON.parse(config.data) });
    finish = outcome => (outcome === 'fail' ? fail(new axios.AxiosError('timeout of 5000ms exceeded', 'ECONNABORTED', config, {})) : resolve(response(config, null)));
  }));
  signedIn(env);
  const result = env.useAuthStore.getState().logout();
  const state = env.useAuthStore.getState();
  assert.equal(state.isAuthenticated, false);
  assert.equal(state.tokens, null);
  assert.equal(state.endReason, 'signedOut');
  assert.equal(env.storage.getItem('accessToken'), null);
  assert.equal(env.storage.getItem('refreshToken'), null);
  assert.equal(env.storage.getItem('authEndReason'), 'signedOut');
  assert.equal(JSON.parse(env.storage.getItem('auth-storage')).state.isAuthenticated, false);
  await result;
  await settle();
  assert.deepEqual(logouts, [{ url: '/auth/logout', timeout: 5000, body: { refreshToken: 'old-refresh' } }]);
  finish('fail');
  await settle();
  assert.equal(env.useAuthStore.getState().isAuthenticated, false);
  assert.equal(env.useAuthStore.getState().endReason, 'signedOut');
  assert.equal(env.storage.getItem('accessToken'), null);
  assert.equal(env.storage.getItem('refreshToken'), null);
});

test('a background logout rejected with 401 keeps the signed-out reason and sends no refresh', async t => {
  const urls = [];
  const env = environment(t, async config => { urls.push(config.url); return reject(config); });
  signedIn(env);
  await env.useAuthStore.getState().logout();
  await settle();
  assert.deepEqual(urls, ['/auth/logout']);
  assert.equal(env.useAuthStore.getState().endReason, 'signedOut');
  assert.equal(env.storage.getItem('authEndReason'), 'signedOut');
  assert.equal(env.storage.getItem('accessToken'), null);
  assert.equal(env.storage.getItem('refreshToken'), null);
});

test('a session restored after an earlier sign-out records expired when its refresh is rejected', async t => {
  const env = environment(t, async config => reject(config));
  env.storage.setItem('authEndReason', 'signedOut');
  signedIn(env);
  await assert.rejects(() => env.api.get('/user-platforms'));
  assert.equal(env.useAuthStore.getState().endReason, 'expired');
  assert.equal(env.storage.getItem('authEndReason'), 'expired');
});

test('restoring a stored session at startup clears a leftover end reason', async t => {
  const env = environment(t, async config => response(config, { id: '1', username: 'admin' }));
  env.storage.setItem('authEndReason', 'signedOut');
  signedIn(env);
  await env.initializeAuthState();
  assert.equal(env.useAuthStore.getState().isAuthenticated, true);
  assert.equal(env.useAuthStore.getState().endReason, null);
  assert.equal(env.storage.getItem('authEndReason'), null);
});

test('a profile response from before a sign-out does not overwrite the next user or their pending load', async t => {
  const pending = [];
  let failProfile = false;
  const env = environment(t, config => {
    if (config.url === '/auth/login') return Promise.resolve(response(config, { accessToken: 'user2-access', refreshToken: 'user2-refresh' }));
    if (config.url === '/auth/logout') return Promise.resolve(response(config, null));
    if (failProfile) return Promise.resolve().then(() => reject(config, 503));
    return new Promise(resolve => pending.push(user => resolve(response(config, user))));
  });
  signedIn(env);
  const store = env.useAuthStore;
  const stale = store.getState().loadCurrentUser();
  while (pending.length < 1) await new Promise(resolve => setImmediate(resolve));
  await store.getState().logout();
  failProfile = true;
  await store.getState().login({ username: 'user2', password: 'secret' });
  failProfile = false;
  assert.equal(store.getState().user, null);
  const current = store.getState().loadCurrentUser();
  while (pending.length < 2) await new Promise(resolve => setImmediate(resolve));
  pending[0]({ id: '1', username: 'user1' });
  await stale;
  assert.equal(store.getState().user, null);
  assert.equal(store.getState().profileLoading, true);
  pending[1]({ id: '2', username: 'user2' });
  await current;
  assert.equal(store.getState().user.username, 'user2');
  assert.equal(store.getState().profileLoading, false);
  assert.equal(store.getState().profileError, null);
});

test('a successful login clears the recorded session end reason', async t => {
  const env = environment(t, async config => {
    if (config.url === '/auth/login') return response(config, { accessToken: 'access', refreshToken: 'refresh' });
    return response(config, { id: '1', username: 'admin' });
  });
  env.storage.setItem('authEndReason', 'expired');
  env.useAuthStore.setState({ endReason: 'expired' });
  await env.useAuthStore.getState().login({ username: 'admin', password: 'secret' });
  assert.equal(env.useAuthStore.getState().endReason, null);
  assert.equal(env.storage.getItem('authEndReason'), null);
});

test('a reloaded page keeps the recorded end reason and a first visit has none', async t => {
  const area = createStorageArea();
  area.values.set('authEndReason', 'expired');
  const reloaded = setup(async () => { throw new Error('Unexpected request'); }, {}, {}, { area });
  t.after(() => reloaded.cleanup());
  await reloaded.initializeAuthState();
  assert.equal(reloaded.useAuthStore.getState().endReason, 'expired');
  const fresh = environment(t, async () => { throw new Error('Unexpected request'); });
  await fresh.initializeAuthState();
  assert.equal(fresh.useAuthStore.getState().isAuthenticated, false);
  assert.equal(fresh.useAuthStore.getState().endReason, null);
  assert.equal(fresh.storage.getItem('authEndReason'), null);
});

test('a profile that fails to load in settings reports an error and loads after a retry', async t => {
  let down = true;
  let release;
  const env = environment(t, config => {
    if (down) return reject(config, 503);
    return new Promise(resolve => { release = () => resolve(response(config, { id: '1', username: 'admin' })); });
  });
  signedIn(env);
  const store = env.useAuthStore;
  await store.getState().loadCurrentUser();
  assert.equal(store.getState().user, null);
  assert.equal(store.getState().profileError, 'Could not load your profile. Please try again.');
  assert.equal(store.getState().profileLoading, false);
  down = false;
  const retry = store.getState().loadCurrentUser();
  assert.equal(store.getState().profileLoading, true);
  assert.equal(store.getState().profileError, 'Could not load your profile. Please try again.');
  while (!release) await new Promise(resolve => setImmediate(resolve));
  release();
  await retry;
  assert.equal(store.getState().user.username, 'admin');
  assert.equal(store.getState().profileError, null);
  assert.equal(store.getState().profileLoading, false);
});

test('reopening the settings dialog clears a profile load error from the previous visit', async t => {
  const env = environment(t, config => reject(config, 503));
  signedIn(env);
  const store = env.useAuthStore;
  await store.getState().loadCurrentUser();
  assert.equal(store.getState().profileError, 'Could not load your profile. Please try again.');
  store.getState().resetSettingsDialog();
  assert.equal(store.getState().profileError, null);
});
