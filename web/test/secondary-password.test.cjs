const { test } = require('node:test');
const assert = require('node:assert/strict');
const axios = require('axios');
const { setup, response, signedIn, jwtFor } = require('./auth-harness.cjs');

/** 构造带响应状态码与响应头的请求错误。 */
function fail(config, status, headers = {}) {
  throw new axios.AxiosError('Request failed', 'ERR_BAD_REQUEST', config, null,
    { config, data: { message: 'English server text' }, status, statusText: 'test', headers });
}

/** 已登录、资料中尚未设置二级密码的用户。 */
const profile = { id: '1', username: 'admin', isActive: true, hasSecondaryPassword: false };

/** 构造一张卡片授权 5 分钟后到期的卡片明文。 */
const card = id => ({ accountName: `${id}@example.com`, token: '123456', expiresAt: 30000, cardGrant: `card-${id}`, cardDeadline: Date.now() + 5 * 60 * 1000 });

/** 已启用模拟计时器的测试，同一测试多次启动标签页时只启用一次。 */
const mockedTests = new WeakSet();

/** 去掉跨 vm 上下文的原型，便于与本上下文的字面量做深比较。 */
const plain = value => JSON.parse(JSON.stringify(value));

/** 启动一个已登录的标签页，记录每个请求，并安装遮罩 store；reply 决定二级密码路由的应答。 */
function environment(t, reply, user = profile) {
  if (!mockedTests.has(t)) {
    t.mock.timers.enable({ apis: ['setTimeout'] });
    mockedTests.add(t);
  }
  const requests = [];
  const env = setup(async config => {
    const body = typeof config.data === 'string' ? JSON.parse(config.data) : config.data;
    requests.push({ method: config.method, url: config.url, body, authorization: config.headers.Authorization });
    if (config.url === '/auth/refresh') return response(config, { accessToken: 'new-access', refreshToken: 'new-refresh' });
    return reply(config, body);
  });
  t.after(() => env.cleanup());
  signedIn(env);
  env.useAuthStore.setState({ user: user && { ...user } });
  const { usePrivacyStore, PRIVACY_MASK_KEY } = env.loadModule('stores/privacy.store.ts');
  return { env, requests, store: env.useAuthStore, privacy: usePrivacyStore, PRIVACY_MASK_KEY };
}

test('setting a secondary password with the sign-in password updates the flag, masks every card with a broadcast, and bumps the generation', async t => {
  const { env, requests, store, privacy, PRIVACY_MASK_KEY } = environment(t, config => response(config, { message: 'Secondary password updated' }));
  privacy.getState().openWindow('grant');
  privacy.getState().reveal('a', card('a'));
  const dto = { currentPassword: 'Secret123!', newSecondaryPassword: 'hidden1', confirmSecondaryPassword: 'hidden1' };
  await store.getState().setSecondaryPassword(dto);
  assert.deepEqual(requests, [{ method: 'put', url: '/users/secondary-password', body: dto, authorization: 'Bearer old-access' }]);
  const state = store.getState();
  assert.equal(state.user.hasSecondaryPassword, true);
  assert.equal(state.secondaryPasswordSuccess, true);
  assert.equal(state.secondaryPasswordLoading, false);
  assert.equal(state.secondaryPasswordError, null);
  assert.equal(state.isAuthenticated, true);
  assert.equal(privacy.getState().revealed.size, 0);
  assert.equal(privacy.getState().windowOpen(), false);
  assert.notEqual(env.storage.getItem(PRIVACY_MASK_KEY), null);
  const generation = env.storage.getItem(env.SECONDARY_PASSWORD_KEY);
  assert.notEqual(generation, null);
  await store.getState().setSecondaryPassword({ currentSecondaryPassword: 'hidden1', newSecondaryPassword: 'hidden2', confirmSecondaryPassword: 'hidden2' });
  assert.equal(requests.length, 2);
  assert.deepEqual(requests[1].body, { currentSecondaryPassword: 'hidden1', newSecondaryPassword: 'hidden2', confirmSecondaryPassword: 'hidden2' });
  assert.notEqual(env.storage.getItem(env.SECONDARY_PASSWORD_KEY), generation);
});

test('a wrong check password is a field error for the field that was sent, sent once, and keeps the session', async t => {
  for (const [check, message] of [
    [{ currentPassword: 'wrong' }, 'The sign-in password is incorrect.'],
    [{ currentSecondaryPassword: 'wrong' }, 'The secondary password is incorrect.'],
  ]) {
    const { env, requests, store, privacy, PRIVACY_MASK_KEY } = environment(t, config => fail(config, 403), { ...profile, hasSecondaryPassword: true });
    privacy.getState().openWindow('grant');
    privacy.getState().reveal('a', card('a'));
    await assert.rejects(() => store.getState().setSecondaryPassword({ ...check, newSecondaryPassword: 'hidden1', confirmSecondaryPassword: 'hidden1' }));
    const state = store.getState();
    assert.equal(requests.length, 1, JSON.stringify(check));
    assert.equal(state.secondaryPasswordCheckError, message);
    assert.equal(state.secondaryPasswordError, null);
    assert.equal(state.secondaryPasswordSuccess, false);
    assert.equal(state.secondaryPasswordLoading, false);
    assert.equal(state.user.hasSecondaryPassword, true);
    assert.equal(state.isAuthenticated, true);
    assert.equal(env.storage.getItem('accessToken'), 'old-access');
    assert.deepEqual([...privacy.getState().revealed], ['a']);
    assert.equal(privacy.getState().windowOpen(), true);
    assert.equal(env.storage.getItem(PRIVACY_MASK_KEY), null);
    assert.equal(env.storage.getItem(env.SECONDARY_PASSWORD_KEY), null);
    privacy.getState().maskAll({ broadcast: false });
    env.cleanup();
  }
});

test('a rejected or throttled save is a form error and changes nothing', async t => {
  for (const [status, headers, message] of [
    [400, {}, 'The new secondary password was rejected. It needs at least 6 characters, must match the confirmation, and must differ from your sign-in password.'],
    [429, { 'retry-after': '30' }, 'Too many attempts. Please try again in 30 seconds.'],
    [503, {}, 'Could not save the secondary password. Please try again.'],
  ]) {
    const { env, store } = environment(t, config => fail(config, status, headers));
    await assert.rejects(() => store.getState().setSecondaryPassword({ currentPassword: 'Secret123!', newSecondaryPassword: 'hidden1', confirmSecondaryPassword: 'hidden1' }));
    const state = store.getState();
    assert.equal(state.secondaryPasswordError, message);
    assert.equal(state.secondaryPasswordCheckError, null);
    assert.equal(state.user.hasSecondaryPassword, false);
    assert.equal(env.storage.getItem(env.SECONDARY_PASSWORD_KEY), null);
    env.cleanup();
  }
});

test('clearing the secondary password sends the sign-in password, clears the flag, masks every card with a broadcast, and bumps the generation', async t => {
  const { env, requests, store, privacy, PRIVACY_MASK_KEY } = environment(t, config => response(config, '', 204), { ...profile, hasSecondaryPassword: true });
  privacy.getState().openWindow('grant');
  privacy.getState().reveal('a', card('a'));
  await store.getState().clearSecondaryPassword({ currentPassword: 'Secret123!' });
  assert.deepEqual(requests, [{ method: 'delete', url: '/users/secondary-password', body: { currentPassword: 'Secret123!' }, authorization: 'Bearer old-access' }]);
  const state = store.getState();
  assert.equal(state.user.hasSecondaryPassword, false);
  assert.equal(state.clearSecondaryPasswordSuccess, true);
  assert.equal(state.clearSecondaryPasswordLoading, false);
  assert.equal(privacy.getState().revealed.size, 0);
  assert.equal(privacy.getState().windowOpen(), false);
  assert.notEqual(env.storage.getItem(PRIVACY_MASK_KEY), null);
  assert.notEqual(env.storage.getItem(env.SECONDARY_PASSWORD_KEY), null);
});

test('a wrong sign-in password when clearing is a field error and keeps the secondary password', async t => {
  const { env, requests, store } = environment(t, config => fail(config, 403), { ...profile, hasSecondaryPassword: true });
  await assert.rejects(() => store.getState().clearSecondaryPassword({ currentPassword: 'wrong' }));
  const state = store.getState();
  assert.equal(requests.length, 1);
  assert.equal(state.clearSecondaryPasswordCheckError, 'The sign-in password is incorrect.');
  assert.equal(state.clearSecondaryPasswordError, null);
  assert.equal(state.user.hasSecondaryPassword, true);
  assert.equal(state.isAuthenticated, true);
  assert.equal(env.storage.getItem(env.SECONDARY_PASSWORD_KEY), null);
});

test('verification stores the returned grant without showing a card and tells each failure apart', async t => {
  let reply = config => response(config, { revealGrant: 'grant', revealGrantExpiresAt: 300000 });
  const { requests, store, privacy } = environment(t, config => reply(config), { ...profile, hasSecondaryPassword: true });
  assert.deepEqual(plain(await store.getState().verifySecondaryPassword('hidden1')), { status: 'verified' });
  assert.deepEqual(requests, [{ method: 'post', url: '/users/secondary-password/verify', body: { secondaryPassword: 'hidden1' }, authorization: 'Bearer old-access' }]);
  assert.equal(privacy.getState().revealed.size, 0);
  assert.equal(privacy.getState().grant.value, 'grant');
  assert.equal(privacy.getState().windowOpen(), true);
  privacy.getState().endWindow();
  const cases = [
    [config => fail(config, 403), { status: 'wrongPassword', message: 'The secondary password is incorrect.', retryAfterSeconds: null }],
    [config => fail(config, 429, { 'retry-after': '45' }), { status: 'throttled', message: 'Too many attempts. Please try again in 45 seconds.', retryAfterSeconds: 45 }],
    [config => fail(config, 429), { status: 'throttled', message: 'Too many attempts. Please try again later.', retryAfterSeconds: null }],
    [config => fail(config, 503), { status: 'failed', message: 'Could not verify the secondary password. Please try again.', retryAfterSeconds: null }],
    [config => { throw new axios.AxiosError('Network Error', 'ERR_NETWORK', config, {}); }, { status: 'failed', message: 'Network error. Please check your connection.', retryAfterSeconds: null }],
  ];
  for (const [failure, expected] of cases) {
    reply = failure;
    assert.deepEqual(plain(await store.getState().verifySecondaryPassword('wrong')), expected);
    assert.equal(store.getState().user.hasSecondaryPassword, true);
  }
  assert.equal(requests.length, 1 + cases.length);
  assert.equal(store.getState().isAuthenticated, true);
  assert.equal(privacy.getState().revealed.size, 0);
  assert.equal(privacy.getState().windowOpen(), false);
});

test('a verification answered 409 reports that none is set and clears the local flag', async t => {
  const { store } = environment(t, config => fail(config, 409), { ...profile, hasSecondaryPassword: true });
  assert.deepEqual(plain(await store.getState().verifySecondaryPassword('hidden1')), {
    status: 'notSet',
    message: 'No secondary password is set. Set one in User Settings first.',
    retryAfterSeconds: null,
  });
  assert.equal(store.getState().user.hasSecondaryPassword, false);
});

test('reopening the settings dialog clears secondary-password messages, and an earlier request still updates the flag', async t => {
  const pending = [];
  const { env, store } = environment(t, config => new Promise(resolve => pending.push(() => resolve(response(config, { message: 'ok' })))));
  const save = store.getState().setSecondaryPassword({ currentPassword: 'Secret123!', newSecondaryPassword: 'hidden1', confirmSecondaryPassword: 'hidden1' });
  while (pending.length < 1) await new Promise(resolve => setImmediate(resolve));
  store.getState().resetSettingsDialog();
  pending[0]();
  await save;
  let state = store.getState();
  assert.equal(state.secondaryPasswordSuccess, false);
  assert.equal(state.secondaryPasswordLoading, false);
  assert.equal(state.user.hasSecondaryPassword, true);
  assert.notEqual(env.storage.getItem(env.SECONDARY_PASSWORD_KEY), null);
  store.setState({ secondaryPasswordError: 'a', secondaryPasswordCheckError: 'b', clearSecondaryPasswordError: 'c', clearSecondaryPasswordCheckError: 'd', clearSecondaryPasswordSuccess: true });
  store.getState().resetSecondaryPasswordState();
  state = store.getState();
  for (const key of ['secondaryPasswordError', 'secondaryPasswordCheckError', 'clearSecondaryPasswordError', 'clearSecondaryPasswordCheckError']) {
    assert.equal(state[key], null, key);
  }
  assert.equal(state.clearSecondaryPasswordSuccess, false);
});

test('a second save while one is pending sends no second request', async t => {
  const pending = [];
  const { requests, store } = environment(t, config => new Promise(resolve => pending.push(() => resolve(response(config, { message: 'ok' })))));
  const dto = { currentPassword: 'Secret123!', newSecondaryPassword: 'hidden1', confirmSecondaryPassword: 'hidden1' };
  const first = store.getState().setSecondaryPassword(dto);
  await store.getState().setSecondaryPassword(dto);
  while (pending.length < 1) await new Promise(resolve => setImmediate(resolve));
  assert.equal(requests.length, 1);
  pending[0]();
  await first;
});

test('reloading the profile replaces a loaded user and ignores an older pending response', async t => {
  const pending = [];
  const { store } = environment(t, config => new Promise(resolve => pending.push(user => resolve(response(config, user)))));
  const skipped = store.getState().loadCurrentUser();
  await skipped;
  assert.equal(pending.length, 0);
  store.setState({ user: null });
  const older = store.getState().loadCurrentUser();
  const reload = store.getState().loadCurrentUser({ reload: true });
  while (pending.length < 2) await new Promise(resolve => setImmediate(resolve));
  pending[1]({ ...profile, hasSecondaryPassword: true });
  await reload;
  pending[0]({ ...profile, hasSecondaryPassword: false });
  await older;
  assert.equal(store.getState().user.hasSecondaryPassword, true);
  assert.equal(store.getState().profileLoading, false);
});

test('a failed background reload keeps the loaded profile without an error', async t => {
  const { store } = environment(t, config => fail(config, 503));
  await store.getState().loadCurrentUser({ reload: true });
  const state = store.getState();
  assert.equal(state.user.username, 'admin');
  assert.equal(state.profileError, null);
  assert.equal(state.profileLoading, false);
});

/** 在本地写入二级密码标记的四种变更：名称、变更前标记、变更后标记、二级密码路由的应答与发起变更的调用。 */
const flagChanges = [
  ['set', false, true, config => response(config, { message: 'ok' }), store => store.getState().setSecondaryPassword({ currentPassword: 'Secret123!', newSecondaryPassword: 'hidden1', confirmSecondaryPassword: 'hidden1' })],
  ['clear', true, false, config => response(config, '', 204), store => store.getState().clearSecondaryPassword({ currentPassword: 'Secret123!' })],
  ['verify 409', true, false, config => fail(config, 409), store => store.getState().verifySecondaryPassword('hidden1')],
  ['verify', false, true, config => response(config, { revealGrant: 'late', revealGrantExpiresAt: 300000 }), store => store.getState().verifySecondaryPassword('hidden1')],
];

/** 等待已排队的异步工作直到条件成立，最多等待有限轮次。 */
async function until(condition) {
  for (let turn = 0; turn < 100 && !condition(); turn++) await new Promise(resolve => setImmediate(resolve));
}

test('a local change of the flag discards a profile reload still pending and starts a new reload whose reply is applied', async t => {
  for (const [name, before, after, reply, change] of flagChanges) {
    const pending = [];
    const { env, requests, store } = environment(t, config => (config.url === '/users/profile'
      ? new Promise(resolve => pending.push(user => resolve(response(config, user))))
      : reply(config)), { ...profile, hasSecondaryPassword: before });
    const stale = store.getState().loadCurrentUser({ reload: true });
    await until(() => pending.length === 1);
    await change(store);
    assert.equal(store.getState().user.hasSecondaryPassword, after, name);
    await until(() => pending.length === 2);
    assert.equal(pending.length, 2, name);
    assert.equal(store.getState().profileLoading, true, name);
    pending[0]({ ...profile, username: 'stale', hasSecondaryPassword: before });
    await stale;
    assert.equal(store.getState().user.hasSecondaryPassword, after, name);
    assert.equal(store.getState().user.username, 'admin', name);
    assert.equal(store.getState().profileLoading, true, name);
    pending[1]({ ...profile, username: 'renamed', hasSecondaryPassword: before });
    await until(() => !store.getState().profileLoading);
    assert.equal(store.getState().user.hasSecondaryPassword, before, name);
    assert.equal(store.getState().user.username, 'renamed', name);
    assert.equal(requests.filter(request => request.url === '/users/profile').length, 2, name);
    env.cleanup();
  }
});

test('a local change of the flag with no profile reload pending sends no profile request', async t => {
  for (const [name, before, after, reply, change] of flagChanges) {
    const { env, requests, store } = environment(t, reply, { ...profile, hasSecondaryPassword: before });
    await change(store);
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(store.getState().user.hasSecondaryPassword, after, name);
    assert.equal(store.getState().profileLoading, false, name);
    assert.deepEqual(requests.map(request => request.url).filter(url => url === '/users/profile'), [], name);
    env.cleanup();
  }
});

test('a reply that arrives after the session changed to another user leaves the flag, the cards, and the generations of the new user alone', async t => {
  const other = { id: '2', username: 'bob', isActive: true };
  for (const [name, before, , reply, change] of flagChanges) {
    const gates = [];
    const { env, store, privacy, PRIVACY_MASK_KEY } = environment(t, config => {
      if (config.url === '/auth/login') return response(config, { accessToken: jwtFor('2'), refreshToken: 'r2' });
      if (config.url === '/users/profile') return response(config, { ...other, hasSecondaryPassword: before });
      return new Promise(resolve => gates.push(resolve)).then(() => reply(config));
    }, { ...profile, hasSecondaryPassword: before });
    const result = change(store).catch(() => undefined);
    await until(() => gates.length === 1);
    await store.getState().login({ username: 'bob', password: 'Secret123!' });
    assert.equal(store.getState().user.id, '2', name);
    privacy.getState().openWindow('grant');
    privacy.getState().reveal('b', card('b'));
    const maskGeneration = env.storage.getItem(PRIVACY_MASK_KEY);
    const secondaryGeneration = env.storage.getItem(env.SECONDARY_PASSWORD_KEY);
    gates[0]();
    const outcome = await result;
    if (name === 'verify') assert.equal(outcome.status, 'failed', name);
    await new Promise(resolve => setImmediate(resolve));
    const { user } = store.getState();
    assert.equal(user.id, '2', name);
    assert.equal(user.hasSecondaryPassword, before, name);
    assert.deepEqual([...privacy.getState().revealed], ['b'], name);
    assert.equal(privacy.getState().windowOpen(), true, name);
    assert.equal(privacy.getState().grant.value, 'grant', name);
    assert.equal(env.storage.getItem(PRIVACY_MASK_KEY), maskGeneration, name);
    assert.equal(env.storage.getItem(env.SECONDARY_PASSWORD_KEY), secondaryGeneration, name);
    env.cleanup();
  }
});
