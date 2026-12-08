const { test } = require('node:test');
const assert = require('node:assert/strict');
const { setup, createStorageArea, settle, response, reject, signedIn, jwtFor } = require('./auth-harness.cjs');

/** 模拟轮换 refresh token、密码修改会使旧令牌失效的服务器，并记录 refresh 调用。 */
function createServer() {
  const server = {
    access: new Set(['old-access']),
    refresh: 'old-refresh',
    refreshCalls: [],
    logouts: [],
    hold: null,
    pending: null,
    rotate(accessToken, refreshToken) {
      server.access = new Set([accessToken]);
      server.refresh = refreshToken;
      return { accessToken, refreshToken };
    },
    async adapter(config) {
      const body = typeof config.data === 'string' ? JSON.parse(config.data) : config.data;
      if (config.url === '/auth/refresh') {
        const call = server.refreshCalls.push(body.refreshToken);
        const tokens = body.refreshToken === server.refresh ? server.rotate(`access-${call}`, `refresh-${call}`) : null;
        if (server.hold) await server.hold(call);
        return tokens ? response(config, tokens) : reject(config);
      }
      if (config.url === '/auth/logout') {
        server.logouts.push(body.refreshToken);
        server.rotate('none', 'none');
        return response(config, null, 204);
      }
      const bearer = config.headers.Authorization?.replace('Bearer ', '');
      if (config.url === '/users/password') {
        if (!server.access.has(bearer)) return reject(config);
        return response(config, { message: 'Password updated', ...server.rotate('changed-access', 'changed-refresh') });
      }
      const held = server.pending?.(config, bearer);
      if (held) return held;
      if (!server.access.has(bearer)) return reject(config);
      return response(config, { data: [], total: 0, hasMore: false, bearer });
    },
  };
  return server;
}

/** 在同一个 localStorage 上启动两个已登录的标签页。 */
async function tabs(t, server) {
  const area = createStorageArea();
  const first = setup(config => server.adapter(config), {}, {}, { area });
  const second = setup(config => server.adapter(config), {}, {}, { area });
  t.after(() => { first.cleanup(); second.cleanup(); });
  signedIn(first);
  signedIn(second);
  await settle();
  return [first, second];
}

test('signing out in one tab signs out the other and clears its codes', async t => {
  const server = createServer();
  const [first, second] = await tabs(t, server);
  const bindings = second.loadStore();
  t.after(second.loadModule('stores/session-reset.ts').registerSessionReset());
  second.useAuthStore.setState({ user: { id: '1' } });
  bindings.setState({ userPlatforms: [{ id: 'a' }], total: 1, otpData: new Map([['a', { expiresAt: 1 }]]) });
  await first.useAuthStore.getState().logout();
  await settle();
  const state = second.useAuthStore.getState();
  assert.equal(state.isAuthenticated, false);
  assert.equal(state.tokens, null);
  assert.equal(state.user, null);
  assert.equal(bindings.getState().userPlatforms.length, 0);
  assert.equal(bindings.getState().otpData.size, 0);
});

test('Ending a session is visible: signing out in one tab shows the other tab the login page without the expired notice', async t => {
  const server = createServer();
  const [first, second] = await tabs(t, server);
  await first.useAuthStore.getState().logout();
  await settle();
  for (const tab of [first, second]) {
    const state = tab.useAuthStore.getState();
    assert.equal(state.isAuthenticated, false);
    assert.equal(state.endReason, 'signedOut');
  }
  assert.deepEqual(server.logouts, ['old-refresh']);
});

test('a session that expires in one tab shows the expired notice in the other tab', async t => {
  const server = createServer();
  const [first, second] = await tabs(t, server);
  server.access.clear();
  server.refresh = 'revoked';
  await assert.rejects(() => first.api.get('/user-platforms'));
  await settle();
  for (const tab of [first, second]) {
    const state = tab.useAuthStore.getState();
    assert.equal(state.isAuthenticated, false);
    assert.equal(state.endReason, 'expired');
  }
});

test('a tab that learns of the token removal before the end reason still shows the reason', async t => {
  const [first, second] = await tabs(t, createServer());
  first.storage.removeItem('accessToken');
  first.storage.removeItem('refreshToken');
  first.storage.setItem('authGeneration', 'ended');
  await settle();
  assert.equal(second.useAuthStore.getState().isAuthenticated, false);
  assert.equal(second.useAuthStore.getState().endReason, 'expired');
  first.storage.setItem('authEndReason', 'signedOut');
  await settle();
  assert.equal(second.useAuthStore.getState().endReason, 'signedOut');
});

test('concurrent refreshes in two tabs leave both signed in with the winning tokens', async t => {
  const server = createServer();
  const waiting = [];
  server.hold = () => new Promise(resolve => {
    waiting.push(resolve);
    if (waiting.length === 2) {
      (async () => {
        waiting[0]();
        await settle();
        waiting[1]();
      })();
    }
  });
  const [first, second] = await tabs(t, server);
  server.access.clear();
  const results = await Promise.all([first.api.get('/user-platforms'), second.api.get('/user-platforms')]);
  assert.deepEqual(server.refreshCalls, ['old-refresh', 'old-refresh']);
  assert.deepEqual(results.map(result => result.bearer), ['access-1', 'access-1']);
  for (const tab of [first, second]) {
    const state = tab.useAuthStore.getState();
    assert.equal(state.isAuthenticated, true);
    assert.equal(state.tokens.accessToken, 'access-1');
    assert.equal(state.tokens.refreshToken, 'refresh-1');
  }
  assert.equal(first.storage.getItem('refreshToken'), 'refresh-1');
});

test('a password change in one tab leaves the other tab signed in with the new tokens', async t => {
  const server = createServer();
  let release;
  server.pending = (config, bearer) => {
    if (bearer !== 'old-access' || config.url !== '/user-platforms/otp/batch') return null;
    server.pending = null;
    return new Promise(resolve => { release = resolve; }).then(() => reject(config));
  };
  const [first, second] = await tabs(t, server);
  const inFlight = second.api.post('/user-platforms/otp/batch', { ids: ['a'] });
  await settle();
  await first.useAuthStore.getState().updatePassword({ currentPassword: 'Oldpass1!', newPassword: 'Newpass1!', confirmPassword: 'Newpass1!' });
  await settle();
  assert.equal(second.useAuthStore.getState().tokens.accessToken, 'changed-access');
  release();
  assert.equal((await inFlight).bearer, 'changed-access');
  assert.equal((await second.api.get('/user-platforms')).bearer, 'changed-access');
  assert.deepEqual(server.refreshCalls, []);
  assert.equal(second.useAuthStore.getState().isAuthenticated, true);
  assert.equal(second.useAuthStore.getState().tokens.refreshToken, 'changed-refresh');
});

/** 等待服务器收到指定次数的 refresh 请求。 */
async function refreshesArrived(server, count) {
  while (server.refreshCalls.length < count) await new Promise(resolve => setImmediate(resolve));
}

test('a tab whose refresh is rejected before the winning tab stores its tokens adopts them and stays signed in', async t => {
  const server = createServer();
  let releaseWinner;
  server.hold = call => (call === 1 ? new Promise(resolve => { releaseWinner = resolve; }) : undefined);
  const [first, second] = await tabs(t, server);
  for (const tab of [first, second]) Object.assign(tab.refreshRaceTiming, { waitMs: 1000, pollMs: 10 });
  server.access.clear();
  const results = Promise.all([first.api.get('/user-platforms'), second.api.get('/user-platforms')]);
  await refreshesArrived(server, 2);
  await settle();
  assert.equal(second.useAuthStore.getState().isAuthenticated, true);
  assert.equal(second.storage.getItem('refreshToken'), 'old-refresh');
  releaseWinner();
  assert.deepEqual((await results).map(result => result.bearer), ['access-1', 'access-1']);
  for (const tab of [first, second]) {
    const state = tab.useAuthStore.getState();
    assert.equal(state.isAuthenticated, true);
    assert.equal(state.tokens.refreshToken, 'refresh-1');
  }
  assert.equal(first.storage.getItem('refreshToken'), 'refresh-1');
});

test('a refresh that completes after another tab signed out does not restore the session and revokes the new token', async t => {
  const server = createServer();
  let releaseRefresh;
  server.hold = () => new Promise(resolve => { releaseRefresh = resolve; });
  const [first, second] = await tabs(t, server);
  server.access.clear();
  const request = first.api.get('/user-platforms');
  await refreshesArrived(server, 1);
  server.hold = null;
  await second.useAuthStore.getState().logout();
  await settle();
  assert.equal(first.useAuthStore.getState().isAuthenticated, false);
  releaseRefresh();
  await assert.rejects(request, /Session ended during token refresh/);
  await settle();
  assert.equal(first.storage.getItem('accessToken'), null);
  assert.equal(first.storage.getItem('refreshToken'), null);
  assert.deepEqual(server.logouts, ['old-refresh', 'refresh-1']);
  for (const tab of [first, second]) {
    assert.equal(tab.useAuthStore.getState().isAuthenticated, false);
    assert.equal(tab.useAuthStore.getState().tokens, null);
    assert.equal(tab.useAuthStore.getState().endReason, 'signedOut');
  }
  assert.equal(first.storage.getItem('authEndReason'), 'signedOut');
});

test('a tab that receives tokens of a different user reloads the profile and resets its bindings', async t => {
  const subject = config => JSON.parse(Buffer.from(config.headers.Authorization.split('.')[1], 'base64url').toString()).sub;
  const adapter = async config => {
    if (config.url === '/auth/login') {
      return response(config, { accessToken: jwtFor('user2'), refreshToken: 'user2-refresh' });
    }
    if (config.url === '/users/profile') return response(config, { id: subject(config) });
    return response(config, { data: [], total: 0, hasMore: false });
  };
  const area = createStorageArea();
  const first = setup(adapter, {}, {}, { area });
  const second = setup(adapter, {}, {}, { area });
  t.after(() => { first.cleanup(); second.cleanup(); });
  const tokens = { accessToken: jwtFor('user1'), refreshToken: 'user1-refresh' };
  first.storage.setItem('accessToken', tokens.accessToken);
  first.storage.setItem('refreshToken', tokens.refreshToken);
  first.useAuthStore.setState({ isAuthenticated: true, tokens, user: { id: 'user1' } });
  second.useAuthStore.setState({ isAuthenticated: false, tokens: null, user: null });
  const bindings = first.loadStore();
  t.after(first.loadModule('stores/session-reset.ts').registerSessionReset());
  bindings.setState({ userPlatforms: [{ id: 'a' }], total: 1 });
  await settle();
  await second.useAuthStore.getState().login({ username: 'user2', password: 'secret' });
  await settle();
  assert.equal(second.useAuthStore.getState().user.id, 'user2');
  assert.equal(first.useAuthStore.getState().tokens.accessToken, jwtFor('user2'));
  assert.equal(first.useAuthStore.getState().user.id, 'user2');
  assert.equal(bindings.getState().userPlatforms.length, 0);
});

test('a tab that receives tokens of a different user resets its bindings even when the profile fails to load', async t => {
  let profiles = 0;
  const adapter = async config => {
    if (config.url === '/auth/login') {
      return response(config, { accessToken: jwtFor('user2'), refreshToken: 'user2-refresh' });
    }
    if (config.url === '/users/profile') {
      profiles += 1;
      return profiles === 1 ? response(config, { id: 'user2' }) : reject(config, 503);
    }
    return response(config, { data: [], total: 0, hasMore: false });
  };
  const area = createStorageArea();
  const first = setup(adapter, {}, { console: { error() {} } }, { area });
  const second = setup(adapter, {}, {}, { area });
  t.after(() => { first.cleanup(); second.cleanup(); });
  const tokens = { accessToken: jwtFor('user1'), refreshToken: 'user1-refresh' };
  first.storage.setItem('accessToken', tokens.accessToken);
  first.storage.setItem('refreshToken', tokens.refreshToken);
  first.useAuthStore.setState({ isAuthenticated: true, tokens, user: { id: 'user1' } });
  second.useAuthStore.setState({ isAuthenticated: false, tokens: null, user: null });
  const bindings = first.loadStore();
  bindings.setState({ userPlatforms: [{ id: 'a' }], total: 1 });
  await settle();
  await second.useAuthStore.getState().login({ username: 'user2', password: 'secret' });
  await settle();
  assert.ok(profiles >= 2);
  assert.equal(first.useAuthStore.getState().tokens.accessToken, jwtFor('user2'));
  assert.equal(first.useAuthStore.getState().isAuthenticated, true);
  assert.equal(first.useAuthStore.getState().user, null);
  assert.equal(bindings.getState().userPlatforms.length, 0);
});

/** 按 Bearer 令牌的 sub 返回资料与绑定列表的服务器，并记录资料与列表请求。 */
function createUserServer() {
  const server = {
    profiles: [],
    lists: [],
    subject: config => JSON.parse(Buffer.from(config.headers.Authorization.split('.')[1], 'base64url').toString()).sub,
    async adapter(config) {
      if (config.url === '/auth/login') {
        return response(config, { accessToken: jwtFor('user2'), refreshToken: 'user2-refresh' });
      }
      const sub = server.subject(config);
      if (config.url === '/users/profile') {
        server.profiles.push(sub);
        return response(config, { id: sub });
      }
      if (config.url.startsWith('/user-platforms?')) {
        server.lists.push({ sub, url: config.url });
        return response(config, { data: [{ id: `${sub}-binding` }], total: 1, hasMore: false });
      }
      return reject(config, 404);
    },
  };
  return server;
}

/** 启动以 user1 令牌登录的标签页与一个未登录的标签页，first 的本地用户由 user 指定。 */
async function userTabs(t, server, user) {
  const area = createStorageArea();
  const first = setup(config => server.adapter(config), {}, {}, { area });
  const second = setup(config => server.adapter(config), {}, {}, { area });
  t.after(() => { first.cleanup(); second.cleanup(); });
  const tokens = { accessToken: jwtFor('user1'), refreshToken: 'user1-refresh' };
  first.storage.setItem('accessToken', tokens.accessToken);
  first.storage.setItem('refreshToken', tokens.refreshToken);
  first.useAuthStore.setState({ isAuthenticated: true, tokens, user });
  second.useAuthStore.setState({ isAuthenticated: false, tokens: null, user: null });
  const bindings = first.loadStore();
  bindings.setState({ userPlatforms: [{ id: 'user1-binding' }], total: 1, otpData: new Map([['user1-binding', { expiresAt: 1 }]]) });
  await settle();
  return { first, second, bindings };
}

test('a tab signed in as one user that adopts tokens of another user reloads the first page of the new user bindings', async t => {
  const server = createUserServer();
  const { first, second, bindings } = await userTabs(t, server, { id: 'user1' });
  t.after(first.loadModule('stores/session-reset.ts').registerSessionReset());
  await second.useAuthStore.getState().login({ username: 'user2', password: 'secret' });
  await settle();
  assert.equal(first.useAuthStore.getState().user.id, 'user2');
  assert.deepEqual(server.lists, [{ sub: 'user2', url: '/user-platforms?page=1&limit=20&search=' }]);
  assert.deepEqual(bindings.getState().userPlatforms.map(item => item.id), ['user2-binding']);
  assert.equal(bindings.getState().total, 1);
  assert.equal(bindings.getState().otpData.size, 0);
});

test('a tab whose local user is unknown still resets and reloads its bindings when it adopts tokens of another user', async t => {
  const server = createUserServer();
  const { first, second, bindings } = await userTabs(t, server, null);
  await second.useAuthStore.getState().login({ username: 'user2', password: 'secret' });
  await settle();
  assert.equal(first.useAuthStore.getState().user.id, 'user2');
  assert.deepEqual(server.lists.map(item => item.sub), ['user2']);
  assert.deepEqual(bindings.getState().userPlatforms.map(item => item.id), ['user2-binding']);
  assert.equal(bindings.getState().otpData.size, 0);
});

test('a tab that adopts refreshed tokens of the same user keeps its bindings and does not reload the profile', async t => {
  const server = createUserServer();
  const { first, second, bindings } = await userTabs(t, server, null);
  second.storage.setItem('accessToken', jwtFor('user1', 'rotated'));
  second.storage.setItem('refreshToken', 'user1-rotated');
  second.storage.setItem('authGeneration', 'rotated');
  await settle();
  assert.equal(first.useAuthStore.getState().tokens.accessToken, jwtFor('user1', 'rotated'));
  assert.equal(first.useAuthStore.getState().user, null);
  assert.deepEqual(server.profiles, []);
  assert.deepEqual(server.lists, []);
  assert.deepEqual(bindings.getState().userPlatforms.map(item => item.id), ['user1-binding']);
  assert.equal(bindings.getState().otpData.size, 1);
});

test('session reset reloads the bindings when the known user changes and only clears them when the session ends', async t => {
  const server = createUserServer();
  const { first, bindings } = await userTabs(t, server, { id: 'user0' });
  t.after(first.loadModule('stores/session-reset.ts').registerSessionReset());
  first.useAuthStore.setState({ user: { id: 'user1' } });
  await settle();
  assert.deepEqual(server.lists.map(item => item.sub), ['user1']);
  assert.deepEqual(bindings.getState().userPlatforms.map(item => item.id), ['user1-binding']);
  first.useAuthStore.setState({ isAuthenticated: false, tokens: null, user: null });
  await settle();
  assert.equal(server.lists.length, 1);
  assert.equal(bindings.getState().userPlatforms.length, 0);
});

/** 在两个已登录的标签页上安装遮罩事件，并记录每个标签页写入遮罩代数的次数。 */
async function privacyTabs(t, server = createServer()) {
  const tabsWithPrivacy = await tabs(t, server);
  return tabsWithPrivacy.map(tab => {
    const { usePrivacyStore, PRIVACY_MASK_KEY } = tab.loadModule('stores/privacy.store.ts');
    t.after(tab.loadModule('stores/privacy-events.ts').registerPrivacyEvents());
    const broadcasts = [];
    const setItem = tab.storage.setItem;
    tab.storage.setItem = (key, value) => {
      if (key === PRIVACY_MASK_KEY) broadcasts.push(value);
      setItem(key, value);
    };
    return { ...tab, privacy: () => usePrivacyStore.getState(), broadcasts };
  });
}

/** 构造一张卡片授权 5 分钟后到期的卡片明文。 */
const card = id => ({ accountName: `${id}@example.com`, token: '123456', expiresAt: 30000, cardGrant: `card-${id}`, cardDeadline: Date.now() + 5 * 60 * 1000 });

/** 标签页当前存有明文的卡片 id，按字母排序。 */
const plainIn = tab => [...tab.privacy().plain.keys()].sort();

/** 让标签页的页面变为指定可见状态并派发 visibilitychange。 */
function setVisibility(tab, state) {
  tab.document.visibilityState = state;
  tab.document.dispatchEvent(new Event('visibilitychange'));
}

/** 标签页当前明文显示的卡片 id，按字母排序。 */
const shownIn = tab => [...tab.privacy().revealed].sort();

test('a page becoming hidden in one tab masks every card and ends the window in the other tab, which does not broadcast again', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const [first, second] = await privacyTabs(t);
  first.privacy().reveal('a', card('a'));
  second.privacy().openWindow('grant');
  second.privacy().reveal('a', card('a'));
  second.privacy().reveal('b', card('b'));
  assert.deepEqual(plainIn(second), ['a', 'b']);
  setVisibility(first, 'hidden');
  await settle();
  assert.deepEqual(shownIn(first), []);
  assert.deepEqual(shownIn(second), []);
  assert.deepEqual(plainIn(first), []);
  assert.deepEqual(plainIn(second), []);
  assert.equal(second.privacy().grant, null);
  assert.equal(second.privacy().windowOpen(), false);
  assert.equal(first.broadcasts.length, 1);
  assert.deepEqual(second.broadcasts, []);
});

test('hiding one card in one tab keeps it shown in the other tab', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const [first, second] = await privacyTabs(t);
  for (const tab of [first, second]) {
    tab.privacy().openWindow('grant');
    tab.privacy().reveal('a', card('a'));
  }
  first.privacy().hide('a');
  await settle();
  assert.deepEqual(shownIn(first), []);
  assert.deepEqual(plainIn(first), []);
  assert.deepEqual(shownIn(second), ['a']);
  assert.deepEqual(plainIn(second), ['a']);
  assert.equal(second.privacy().windowOpen(), true);
  assert.deepEqual(first.broadcasts, []);
});

test('showing a card or opening the window in one tab leaves every card in the other tab masked', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const [first, second] = await privacyTabs(t);
  first.privacy().openWindow('grant');
  first.privacy().reveal('a', card('a'));
  await settle();
  assert.deepEqual(shownIn(first), ['a']);
  assert.deepEqual(shownIn(second), []);
  assert.deepEqual(plainIn(second), []);
  assert.equal(second.privacy().grant, null);
  assert.equal(second.privacy().windowOpen(), false);
  assert.deepEqual(first.broadcasts, []);
});

test('the time limit of a card in one tab affects only that tab', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const [first, second] = await privacyTabs(t);
  first.privacy().reveal('a', card('a'));
  t.mock.timers.tick(60 * 1000);
  second.privacy().reveal('a', card('a'));
  t.mock.timers.tick(4 * 60 * 1000);
  await settle();
  assert.deepEqual(shownIn(first), []);
  assert.deepEqual(shownIn(second), ['a']);
  t.mock.timers.tick(60 * 1000);
  assert.deepEqual(shownIn(second), []);
  assert.deepEqual(first.broadcasts, []);
  assert.deepEqual(second.broadcasts, []);
});

test('signing out in one tab masks every card in the other tab', async t => {
  const [first, second] = await privacyTabs(t);
  second.privacy().openWindow('grant');
  second.privacy().reveal('a', card('a'));
  await first.useAuthStore.getState().logout();
  await settle();
  assert.equal(second.useAuthStore.getState().isAuthenticated, false);
  assert.deepEqual(shownIn(second), []);
  assert.deepEqual(plainIn(second), []);
  assert.equal(second.privacy().windowOpen(), false);
});

test('setting or clearing the secondary password in one tab reloads the profile of the other tab and masks every card in it', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const server = createServer();
  let hasSecondaryPassword = false;
  const profiles = [];
  server.pending = (config, bearer) => {
    if (config.url === '/users/secondary-password') {
      hasSecondaryPassword = config.method === 'put';
      return response(config, config.method === 'put' ? { message: 'Secondary password updated' } : '', config.method === 'put' ? 200 : 204);
    }
    if (config.url === '/users/profile') {
      profiles.push(bearer);
      return response(config, { id: '1', username: 'admin', isActive: true, hasSecondaryPassword });
    }
    return null;
  };
  const [first, second] = await privacyTabs(t, server);
  for (const tab of [first, second]) {
    tab.useAuthStore.setState({ user: { id: '1', username: 'admin', isActive: true, hasSecondaryPassword: false } });
  }
  second.privacy().openWindow('grant');
  second.privacy().reveal('a', card('a'));
  await first.useAuthStore.getState().setSecondaryPassword({ currentPassword: 'Secret123!', newSecondaryPassword: 'hidden1', confirmSecondaryPassword: 'hidden1' });
  await settle();
  assert.equal(first.useAuthStore.getState().user.hasSecondaryPassword, true);
  assert.equal(second.useAuthStore.getState().user.hasSecondaryPassword, true);
  assert.deepEqual(profiles, ['old-access']);
  assert.deepEqual(shownIn(second), []);
  assert.deepEqual(plainIn(second), []);
  assert.equal(second.privacy().grant, null);
  assert.equal(second.privacy().windowOpen(), false);
  assert.equal(first.broadcasts.length, 1);
  assert.deepEqual(second.broadcasts, []);
  await first.useAuthStore.getState().clearSecondaryPassword({ currentPassword: 'Secret123!' });
  await settle();
  assert.equal(second.useAuthStore.getState().user.hasSecondaryPassword, false);
  assert.equal(profiles.length, 2);
});
