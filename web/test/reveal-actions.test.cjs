const { test } = require('node:test');
const assert = require('node:assert/strict');
const axios = require('axios');
const { setup, response, signedIn } = require('./auth-harness.cjs');

/** 本地墙钟的固定起点。 */
const WALL_BASE = Date.UTC(2026, 0, 1);

/** 服务端时钟比本地墙钟快的毫秒数，用于确认卡片授权到期时刻按响应换算到本地。 */
const SERVER_AHEAD = 7 * 60 * 1000;

/** 去掉跨 vm 上下文的原型，便于与本上下文的字面量做深比较。 */
const plain = value => JSON.parse(JSON.stringify(value));

/** 构造带响应状态码的请求错误。 */
function fail(config, status) {
  throw new axios.AxiosError('Request failed', 'ERR_BAD_REQUEST', config, null,
    { config, data: { message: 'English server text' }, status, statusText: 'test', headers: {} });
}

/** 构造网络错误。 */
function offline(config) {
  throw new axios.AxiosError('Network Error', 'ERR_NETWORK', config, {});
}

/** 当前步的揭示响应，cardGrant 仅在 withCard 为 true 时出现，卡片授权从服务端当前时间起 limit 毫秒后到期。 */
function revealBody(id, { token = '123456', expiresAt = 30000, withCard = true, limit = 5 * 60 * 1000, serverTime } = {}) {
  const body = { accountName: `${id}@example.com`, token, serverTime, expiresAt };
  return withCard ? { ...body, cardGrant: `card-${id}`, cardGrantExpiresAt: serverTime + limit } : body;
}

/** 已启用模拟计时器的测试，同一测试多次启动标签页时只启用一次。 */
const mockedTests = new WeakSet();

/** 启动一个已登录、已设置二级密码的标签页，揭示请求交给 handler 应答，并提供可拨动的单调时钟与墙钟。 */
function fixture(t, handler) {
  if (!mockedTests.has(t)) {
    t.mock.timers.enable({ apis: ['setTimeout'] });
    mockedTests.add(t);
  }
  const clock = { monotonic: 1000, wall: WALL_BASE };
  clock.server = () => clock.wall + SERVER_AHEAD;
  const LocalDate = class extends Date {
    static now() { return clock.wall; }
  };
  const requests = [];
  let reply = handler ?? ((config, id) => response(config, revealBody(id, { serverTime: clock.server() })));
  const env = setup(async config => {
    const body = typeof config.data === 'string' ? JSON.parse(config.data) : config.data;
    if (config.url === '/users/secondary-password/verify') {
      return response(config, { revealGrant: 'fresh-grant', revealGrantExpiresAt: clock.server() + 5 * 60 * 1000 });
    }
    const match = /^\/user-platforms\/([^/]+)\/reveal$/.exec(config.url);
    if (!match) return response(config, null, 204);
    requests.push({ id: match[1], body });
    return reply(config, match[1], body);
  }, {
    '../utils/clock': { monotonicNow: () => clock.monotonic, wallNow: () => clock.wall },
  }, { Date: LocalDate });
  t.after(() => env.cleanup());
  signedIn(env);
  env.useAuthStore.setState({ user: { id: '1', username: 'admin', isActive: true, hasSecondaryPassword: true } });
  const { usePrivacyStore } = env.loadModule('stores/privacy.store.ts');
  const actions = env.loadModule('stores/reveal-actions.ts');
  const bindings = env.loadStore();
  bindings.setState({ userPlatforms: ['a', 'b', 'c'].map(id => ({ id })), total: 3 });
  const privacy = () => usePrivacyStore.getState();
  return {
    env, clock, requests, actions, bindings, privacy,
    setReply(next) { reply = next; },
    /** 写入一个绑定在服务端 expiresAt 结束、本地还剩 remaining 毫秒的验证码窗口。 */
    entry(id, expiresAt, remaining) {
      const otpData = new Map(bindings.getState().otpData);
      otpData.set(id, { expiresIn: 30, serverTime: 0, expiresAt, localExpiresAt: clock.monotonic + remaining, wallExpiresAt: clock.wall + remaining });
      bindings.setState({ otpData });
    },
  };
}

/** 当前明文显示的卡片 id，按字母排序。 */
const shown = privacy => [...privacy().revealed].sort();

/** 当前存有明文的卡片 id，按字母排序。 */
const plainIds = privacy => [...privacy().plain.keys()].sort();

/** 返回一个可从外部决定应答的挂起请求及其放行函数。 */
function deferred() {
  let release;
  const gate = new Promise(resolve => { release = resolve; });
  return { gate, release: value => release(value) };
}

/** 等待已排队的异步工作直到条件成立，最多等待有限轮次。 */
async function until(condition) {
  for (let turn = 0; turn < 100 && !condition(); turn++) await new Promise(resolve => setImmediate(resolve));
}

test('showing a card outside the window asks for verification without a request', async t => {
  const { requests, actions, privacy } = fixture(t);
  assert.deepEqual(plain(await actions.showCard('a')), { status: 'needsVerification' });
  assert.deepEqual(plain(await actions.copyCard('a')), { status: 'needsVerification' });
  assert.deepEqual(requests, []);
  assert.deepEqual(shown(privacy), []);
});

test('showing a card reveals it with the window grant, stores its plain text, and masks it at its card grant deadline mapped to the local clock', async t => {
  const { clock, requests, actions, privacy } = fixture(t, (config, id) =>
    response(config, revealBody(id, { serverTime: clock.server(), limit: 4 * 60 * 1000 })));
  privacy().openWindow('window-grant');
  assert.deepEqual(plain(await actions.showCard('a')), { status: 'shown' });
  assert.deepEqual(plain(requests), [{ id: 'a', body: { grant: 'window-grant', purpose: 'show' } }]);
  assert.deepEqual(shown(privacy), ['a']);
  assert.deepEqual(plain(privacy().plain.get('a')), {
    accountName: 'a@example.com', token: '123456', expiresAt: 30000, cardGrant: 'card-a', cardDeadline: WALL_BASE + 4 * 60 * 1000,
  });
  assert.equal(privacy().windowOpen(), true);
  t.mock.timers.tick(4 * 60 * 1000 - 1);
  assert.deepEqual(shown(privacy), ['a']);
  t.mock.timers.tick(1);
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(plainIds(privacy), []);
});

test('a show response without a card grant fails and stores nothing', async t => {
  const { clock, actions, privacy } = fixture(t, (config, id) =>
    response(config, revealBody(id, { serverTime: clock.server(), withCard: false })));
  privacy().openWindow('window-grant');
  assert.deepEqual(plain(await actions.showCard('a')), { status: 'failed' });
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(plainIds(privacy), []);
});

test('copying a card returns its code with purpose copy and stores nothing', async t => {
  const { clock, requests, actions, privacy } = fixture(t, (config, id) =>
    response(config, revealBody(id, { serverTime: clock.server(), token: '654321', withCard: false })));
  privacy().openWindow('window-grant');
  assert.deepEqual(plain(await actions.copyCard('b')), { status: 'fetched', token: '654321' });
  assert.deepEqual(plain(requests), [{ id: 'b', body: { grant: 'window-grant', purpose: 'copy' } }]);
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(plainIds(privacy), []);
  assert.equal(privacy().windowOpen(), true);
});

test('a shown card refreshes with its own card grant once its step has ended, and only then', async t => {
  const { clock, requests, actions, privacy, setReply, entry } = fixture(t);
  privacy().openWindow('window-grant');
  await actions.showCard('a');
  await actions.showCard('b');
  entry('a', 30000, 2000);
  entry('b', 30000, 2000);
  entry('c', 30000, 2000);
  requests.length = 0;
  setReply((config, id) => response(config, revealBody(id, { serverTime: clock.server(), token: '222222', expiresAt: 60000, withCard: false })));
  await actions.refreshShown(['a', 'c']);
  assert.deepEqual(requests, []);
  clock.monotonic += 2000;
  clock.wall += 2000;
  await actions.refreshShown(['a', 'c']);
  assert.deepEqual(plain(requests), [{ id: 'a', body: { grant: 'card-a', purpose: 'show' } }]);
  assert.deepEqual(plain(privacy().plain.get('a')), {
    accountName: 'a@example.com', token: '222222', expiresAt: 60000, cardGrant: 'card-a', cardDeadline: WALL_BASE + 5 * 60 * 1000,
  });
  assert.equal(privacy().plain.get('b').token, '123456');
  await actions.refreshShown(['a']);
  assert.equal(requests.length, 1);
  entry('a', 60000, 30000);
  await actions.refreshShown(['a']);
  assert.equal(requests.length, 1);
  entry('b', 60000, 30000);
  await actions.refreshShown(['b']);
  assert.deepEqual(plain(requests[1]), { id: 'b', body: { grant: 'card-b', purpose: 'show' } });
  assert.equal(privacy().plain.get('b').token, '222222');
});

test('a refresh already in flight is not sent twice', async t => {
  const { clock, requests, actions, privacy, setReply, entry } = fixture(t);
  privacy().openWindow('window-grant');
  await actions.showCard('a');
  entry('a', 30000, 0);
  requests.length = 0;
  const pending = deferred();
  setReply(config => pending.gate.then(() => response(config, revealBody('a', { serverTime: clock.server(), token: '222222', expiresAt: 60000, withCard: false }))));
  const first = actions.refreshShown(['a']);
  await until(() => requests.length === 1);
  await actions.refreshShown(['a']);
  assert.equal(requests.length, 1);
  pending.release();
  await first;
  assert.equal(privacy().plain.get('a').token, '222222');
});

test('a refresh that fails for another reason keeps the card shown and retries only after the backoff', async t => {
  const { clock, requests, actions, privacy, setReply, entry } = fixture(t);
  privacy().openWindow('window-grant');
  await actions.showCard('a');
  entry('a', 30000, 0);
  requests.length = 0;
  setReply(offline);
  await actions.refreshShown(['a']);
  assert.equal(requests.length, 1);
  assert.deepEqual(shown(privacy), ['a']);
  assert.equal(privacy().plain.get('a').token, '123456');
  clock.monotonic += actions.REFRESH_BACKOFF_MS - 1;
  await actions.refreshShown(['a']);
  assert.equal(requests.length, 1);
  clock.monotonic += 1;
  setReply(config => fail(config, 500));
  await actions.refreshShown(['a']);
  assert.equal(requests.length, 2);
  assert.deepEqual(shown(privacy), ['a']);
});

test('a 403 on a user action ends the window, reports needsVerification, and leaves the card masked and the other cards as they were', async t => {
  const { actions, privacy, setReply } = fixture(t);
  privacy().openWindow('window-grant');
  await actions.showCard('a');
  setReply(config => fail(config, 403));
  assert.deepEqual(plain(await actions.showCard('b')), { status: 'needsVerification' });
  assert.equal(privacy().grant, null);
  assert.equal(privacy().windowOpen(), false);
  assert.deepEqual(shown(privacy), ['a']);
  assert.deepEqual(plainIds(privacy), ['a']);
  privacy().openWindow('window-grant-2');
  assert.deepEqual(plain(await actions.copyCard('b')), { status: 'needsVerification' });
  assert.equal(privacy().grant, null);
  assert.deepEqual(shown(privacy), ['a']);
});

test('a 403 for an older grant does not end a window opened while it was pending', async t => {
  const { actions, privacy, setReply, requests } = fixture(t);
  privacy().openWindow('old-grant');
  const pending = deferred();
  setReply(config => pending.gate.then(() => fail(config, 403)));
  const result = actions.showCard('a');
  await until(() => requests.length === 1);
  privacy().openWindow('new-grant');
  pending.release();
  assert.deepEqual(plain(await result), { status: 'needsVerification' });
  assert.equal(privacy().grant.value, 'new-grant');
});

test('a 403 or 409 on a refresh masks only that card and keeps the window and the other cards', async t => {
  for (const status of [403, 409]) {
    const { env, actions, privacy, setReply, entry } = fixture(t);
    privacy().openWindow('window-grant');
    await actions.showCard('a');
    await actions.showCard('b');
    entry('a', 30000, 0);
    entry('b', 30000, 10000);
    setReply(config => fail(config, status));
    await actions.refreshShown(['a', 'b']);
    assert.deepEqual(shown(privacy), ['b'], String(status));
    assert.deepEqual(plainIds(privacy), ['b'], String(status));
    assert.equal(privacy().windowOpen(), true, String(status));
    assert.equal(env.useAuthStore.getState().user.hasSecondaryPassword, status === 403, String(status));
    privacy().maskAll({ broadcast: false });
    env.cleanup();
  }
});

test('a 409 sets the local flag to false and reports notSet for showing and copying', async t => {
  const { env, actions, privacy, setReply } = fixture(t, config => fail(config, 409));
  privacy().openWindow('window-grant');
  assert.deepEqual(plain(await actions.showCard('a')), { status: 'notSet' });
  assert.equal(env.useAuthStore.getState().user.hasSecondaryPassword, false);
  assert.deepEqual(shown(privacy), []);
  env.useAuthStore.setState({ user: { ...env.useAuthStore.getState().user, hasSecondaryPassword: true } });
  setReply(config => fail(config, 409));
  assert.deepEqual(plain(await actions.copyCard('a')), { status: 'notSet' });
  assert.equal(env.useAuthStore.getState().user.hasSecondaryPassword, false);
});

test('other failures report failed, store nothing, and keep the window', async t => {
  for (const reply of [config => fail(config, 500), config => fail(config, 404), offline]) {
    const { env, actions, privacy } = fixture(t, reply);
    privacy().openWindow('window-grant');
    assert.deepEqual(plain(await actions.showCard('a')), { status: 'failed' });
    assert.deepEqual(plain(await actions.copyCard('a')), { status: 'failed' });
    assert.deepEqual(shown(privacy), []);
    assert.equal(privacy().windowOpen(), true);
    assert.equal(env.useAuthStore.getState().user.hasSecondaryPassword, true);
    privacy().maskAll({ broadcast: false });
    env.cleanup();
  }
});

test('results that arrive after every card was masked are dropped', async t => {
  const { clock, requests, actions, privacy, setReply, entry } = fixture(t);
  privacy().openWindow('window-grant');
  await actions.showCard('c');
  entry('c', 30000, 0);
  requests.length = 0;
  const gates = [];
  setReply((config, id, body) => new Promise(resolve => gates.push(resolve)).then(failure => (failure
    ? fail(config, failure)
    : response(config, revealBody(id, { serverTime: clock.server(), token: '999999', expiresAt: 60000, withCard: body.purpose === 'show' && body.grant === 'window-grant' })))));
  const show = actions.showCard('a');
  const copy = actions.copyCard('b');
  const refresh = actions.refreshShown(['c']);
  await until(() => gates.length === 3);
  privacy().maskAll({ broadcast: false });
  privacy().openWindow('later-grant');
  privacy().reveal('c', { accountName: 'c@example.com', token: '123456', expiresAt: 30000, cardGrant: 'card-c2', cardDeadline: clock.wall + 60000 });
  gates.forEach(release => release());
  assert.deepEqual(plain(await show), { status: 'discarded' });
  assert.deepEqual(plain(await copy), { status: 'discarded' });
  await refresh;
  assert.deepEqual(shown(privacy), ['c']);
  assert.equal(privacy().plain.get('c').token, '123456');
  assert.equal(privacy().plain.has('a'), false);

  const late = actions.showCard('a');
  const lateRefresh = actions.refreshShown(['c']);
  await until(() => gates.length === 5);
  privacy().maskAll({ broadcast: false });
  privacy().openWindow('newest-grant');
  privacy().reveal('c', { accountName: 'c@example.com', token: '123456', expiresAt: 30000, cardGrant: 'card-c2', cardDeadline: clock.wall + 60000 });
  gates[3](403);
  gates[4](403);
  assert.deepEqual(plain(await late), { status: 'discarded' });
  await lateRefresh;
  assert.equal(privacy().grant.value, 'newest-grant');
  assert.deepEqual(shown(privacy), ['c']);
});

test('results that arrive after the user changed are dropped even without a mask', async t => {
  const { clock, env, actions, privacy, setReply, requests } = fixture(t);
  privacy().openWindow('window-grant');
  const gates = [];
  setReply((config, id) => new Promise(resolve => gates.push(resolve)).then(failure => (failure
    ? fail(config, failure)
    : response(config, revealBody(id, { serverTime: clock.server() })))));
  const show = actions.showCard('a');
  const copy = actions.copyCard('b');
  const rejected = actions.showCard('c');
  await until(() => requests.length === 3);
  env.useAuthStore.setState({ user: { id: '2', username: 'bob', isActive: true, hasSecondaryPassword: true } });
  gates[0]();
  gates[1]();
  gates[2](409);
  assert.deepEqual(plain(await show), { status: 'discarded' });
  assert.deepEqual(plain(await copy), { status: 'discarded' });
  assert.deepEqual(plain(await rejected), { status: 'discarded' });
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(plainIds(privacy), []);
  assert.equal(env.useAuthStore.getState().user.hasSecondaryPassword, true);
  assert.equal(privacy().windowOpen(), true);
});

test('verifying the secondary password opens the window with the returned grant until five seconds before it expires', async t => {
  const { env, privacy } = fixture(t);
  assert.deepEqual(plain(await env.useAuthStore.getState().verifySecondaryPassword('hidden1')), { status: 'verified' });
  assert.deepEqual(plain(privacy().grant), { value: 'fresh-grant', expiresAt: WALL_BASE + 5 * 60 * 1000 - 5000 });
  assert.equal(privacy().windowOpen(), true);
  t.mock.timers.tick(5 * 60 * 1000 - 5000);
  assert.equal(privacy().grant, null);
});
