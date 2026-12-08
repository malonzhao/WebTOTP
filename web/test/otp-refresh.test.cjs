const { test } = require('node:test');
const assert = require('node:assert/strict');
const axios = require('axios');
const { setup } = require('./auth-harness.cjs');

/** 用可控的单调时钟与墙钟加载绑定 store。 */
function fixture(t, generateBatchOTP, findAll) {
  let now = 100000;
  let wall = 1700000000000;
  const clock = { monotonicNow: () => now, wallNow: () => wall };
  const env = setup(undefined, {
    '../services/api/user-platforms': { userPlatformsService: { generateBatchOTP, findAll } },
    '../utils/clock': clock,
    '../i18n': { __esModule: true, default: { t: key => key } },
  }, { Date: { now: () => wall } });
  t.after(() => env.cleanup());
  const module = env.loadModule('stores/user-platforms.store.ts');
  const store = module.useUserPlatformsStore;
  store.setState({ userPlatforms: ['a', 'b', 'c'].map(id => ({ id })), total: 3 });
  return {
    store,
    remainingSeconds: id => module.otpRemainingSeconds(store.getState().otpData.get(id), now, wall),
    setTime(value) { now = value; },
    advance(ms) { now += ms; },
    moveWallClock(ms) { wall += ms; },
  };
}
const result = (ids, serverTime = 100000, expiresAt = 120000, unavailable = []) => ({
  items: ids.map(id => ({ id })), unavailable, serverTime, expiresAt,
});

test('coalesces overlapping refreshes and reuses codes for the same window', async t => {
  const calls = [];
  let resolve;
  const { store } = fixture(t, ids => {
    calls.push([...ids]);
    if (calls.length === 1) return new Promise(r => { resolve = r; });
    return Promise.resolve(result(ids));
  });
  const first = store.getState().refreshOTPs(['a', 'b']);
  const overlapping = store.getState().refreshOTPs(['b', 'c']);
  const duplicate = store.getState().refreshOTPs(['a']);
  resolve(result(['a', 'b']));
  await Promise.all([first, overlapping, duplicate]);
  assert.deepEqual(calls, [['a', 'b'], ['c']]);
  await store.getState().refreshOTPs(['a', 'b', 'c']);
  assert.equal(calls.length, 2);
});

test('calibrates server clock and refreshes after time jumps without countdown ticks', async t => {
  let count = 0;
  const { store, setTime } = fixture(t, async ids => {
    count++;
    if (count === 1) {
      setTime(100400);
      return result(ids, 500000, 510000);
    }
    return result(ids, 560000, 570000);
  });
  await store.getState().refreshOTPs(['a', 'b']);
  assert.equal(store.getState().otpData.get('a').localExpiresAt, 110200);
  setTime(160000);
  await store.getState().refreshOTPs(['a', 'b']);
  assert.equal(count, 2);
  assert.ok(store.getState().otpData.get('a').localExpiresAt > 160000);
});

test('backs off on failure and permits later recovery', async t => {
  let count = 0;
  const { store, setTime } = fixture(t, async ids => {
    if (++count === 1) throw new Error('offline');
    return result(ids);
  });
  await store.getState().refreshOTPs(['a']);
  assert.equal(store.getState().refreshingPlatforms.size, 0);
  assert.equal(store.getState().codesError, 'errors.generateOTPFailed');
  await store.getState().refreshOTPs(['a']);
  assert.equal(count, 1);
  setTime(105000);
  await store.getState().refreshOTPs(['a']);
  assert.equal(count, 2);
  assert.equal(store.getState().codesError, null);
});

test('ignores deleted bindings and responses from before logout', async t => {
  let resolve;
  const { store } = fixture(t, () => new Promise(r => { resolve = r; }));
  const pending = store.getState().refreshOTPs(['a', 'b']);
  store.setState({ userPlatforms: [{ id: 'b' }] });
  resolve(result(['a', 'b']));
  await pending;
  assert.equal(store.getState().otpData.has('a'), false);
  const next = store.getState().refreshOTPs(['c']);
  await next;
  store.setState({ userPlatforms: [{ id: 'c' }] });
  const oldSession = store.getState().refreshOTPs(['c']);
  store.getState().resetUserPlatforms();
  resolve(result(['c']));
  await oldSession;
  assert.equal(store.getState().otpData.size, 0);
});

test('splits large loaded lists into bounded batches', async t => {
  const sizes = [];
  const { store } = fixture(t, async ids => { sizes.push(ids.length); return result(ids); });
  const ids = Array.from({ length: 405 }, (_, i) => String(i));
  store.setState({ userPlatforms: ids.map(id => ({ id })) });
  await store.getState().refreshOTPs(ids);
  assert.deepEqual(sizes, [200, 200, 5]);
  assert.equal(store.getState().otpData.size, 405);
});

test('Codes stay current: a binding deleted on another device disappears and the others keep current codes', async t => {
  const calls = [];
  const { store, advance } = fixture(t, async ids => {
    calls.push([...ids]);
    const present = ids.filter(id => id !== 'b');
    const missing = ids.filter(id => id === 'b').map(id => ({ id, reason: 'not_found' }));
    return result(present, 100000, 120000, missing);
  });
  await store.getState().refreshOTPs(['a', 'b', 'c']);
  assert.deepEqual(store.getState().userPlatforms.map(item => item.id), ['a', 'c']);
  assert.equal(store.getState().total, 2);
  assert.equal(store.getState().otpData.has('b'), false);
  assert.ok(store.getState().otpData.has('a'));
  assert.ok(store.getState().otpData.has('c'));
  assert.equal(store.getState().codesError, null);
  advance(20000);
  await store.getState().refreshOTPs(['a', 'b', 'c']);
  assert.deepEqual(calls, [['a', 'b', 'c'], ['a', 'c']]);
  assert.ok(store.getState().otpData.get('a').localExpiresAt > 120000);
});

test('Codes stay current: codes are replaced when the server period ends even after the wall clock moves back a minute', async t => {
  const calls = [];
  const { store, advance, moveWallClock } = fixture(t, async ids => {
    calls.push([...ids]);
    return calls.length === 1 ? result(ids, 1700000010000, 1700000030000) : result(ids, 1700000030000, 1700000060000);
  });
  await store.getState().refreshOTPs(['a', 'b', 'c']);
  assert.equal(store.getState().otpData.get('a').localExpiresAt, 120000);
  moveWallClock(-60000);
  advance(19000);
  await store.getState().refreshOTPs(['a', 'b', 'c']);
  assert.equal(calls.length, 1);
  moveWallClock(-1000);
  advance(1000);
  await store.getState().refreshOTPs(['a', 'b', 'c']);
  assert.equal(calls.length, 2);
  assert.equal(store.getState().otpData.get('a').localExpiresAt, 150000);
});

test('Activation during the back-off: a forced refresh requests codes at once for loaded accounts without a valid code', async t => {
  const calls = [];
  let fail = false;
  const { store, advance } = fixture(t, async ids => {
    calls.push([...ids]);
    if (fail) throw new Error('offline');
    return result(ids);
  });
  await store.getState().refreshOTPs(['a']);
  fail = true;
  await store.getState().refreshOTPs(['b', 'c']);
  assert.equal(store.getState().codesError, 'errors.generateOTPFailed');
  advance(1000);
  await store.getState().refreshOTPs(['a', 'b', 'c']);
  assert.equal(calls.length, 2);
  fail = false;
  await store.getState().refreshOTPs(['a', 'b', 'c'], { force: true });
  assert.deepEqual(calls, [['a'], ['b', 'c'], ['b', 'c']]);
  assert.equal(store.getState().codesError, null);
  assert.ok(store.getState().otpData.has('b'));
});

test('a failed forced refresh sets a new back-off for automatic refreshes', async t => {
  const calls = [];
  const { store, advance } = fixture(t, async ids => {
    calls.push([...ids]);
    throw new Error('offline');
  });
  await store.getState().refreshOTPs(['a']);
  advance(4000);
  await store.getState().refreshOTPs(['a'], { force: true });
  assert.equal(calls.length, 2);
  advance(4000);
  await store.getState().refreshOTPs(['a']);
  assert.equal(calls.length, 2);
  advance(1000);
  await store.getState().refreshOTPs(['a']);
  assert.equal(calls.length, 3);
});

test('a forced refresh joins the request in flight before deciding what to request', async t => {
  const calls = [];
  let resolve;
  const { store } = fixture(t, ids => {
    calls.push([...ids]);
    return new Promise(r => { resolve = () => r(result(ids)); });
  });
  const automatic = store.getState().refreshOTPs(['a', 'b', 'c']);
  const forced = store.getState().refreshOTPs(['a', 'b', 'c'], { force: true });
  resolve();
  await Promise.all([automatic, forced]);
  assert.deepEqual(calls, [['a', 'b', 'c']]);
});

test('Undecryptable accounts are not requested until the account list reloads', async t => {
  const calls = [];
  const { store, advance } = fixture(t, async ids => {
    calls.push([...ids]);
    const present = ids.filter(id => id !== 'b');
    const broken = ids.filter(id => id === 'b').map(id => ({ id, reason: 'undecryptable' }));
    return result(present, 100000, 120000, broken);
  }, async () => ({ data: ['a', 'b', 'c'].map(id => ({ id })), total: 3, hasMore: false }));
  await store.getState().refreshOTPs(['a', 'b', 'c']);
  assert.deepEqual([...store.getState().undecryptable], ['b']);
  assert.deepEqual(store.getState().userPlatforms.map(item => item.id), ['a', 'b', 'c']);
  assert.equal(store.getState().total, 3);
  assert.equal(store.getState().otpData.has('b'), false);
  await store.getState().refreshOTPs(['a', 'b', 'c'], { force: true });
  assert.equal(calls.length, 1);
  advance(20000);
  await store.getState().refreshOTPs(['a', 'b', 'c'], { force: true });
  assert.deepEqual(calls.at(-1), ['a', 'c']);
  await store.getState().loadUserPlatforms();
  assert.equal(store.getState().undecryptable.size, 0);
  advance(20000);
  await store.getState().refreshOTPs(['a', 'b', 'c']);
  assert.deepEqual(calls.at(-1), ['a', 'b', 'c']);
});

test('Valid codes are left unchanged by a forced refresh', async t => {
  const calls = [];
  const { store, advance } = fixture(t, async ids => { calls.push([...ids]); return result(ids); });
  await store.getState().refreshOTPs(['a', 'b', 'c']);
  const before = store.getState().otpData;
  const entries = ['a', 'b', 'c'].map(id => before.get(id));
  advance(10000);
  await store.getState().refreshOTPs(['a', 'b', 'c'], { force: true });
  assert.equal(calls.length, 1);
  assert.equal(store.getState().otpData, before);
  assert.deepEqual(['a', 'b', 'c'].map(id => store.getState().otpData.get(id)), entries);
  assert.equal(store.getState().refreshingPlatforms.size, 0);
});

test('Codes stay current: a code expires when the wall clock passes its end while the monotonic clock stood still during sleep', async t => {
  const calls = [];
  const { store, moveWallClock, remainingSeconds } = fixture(t, async ids => {
    calls.push([...ids]);
    return calls.length === 1 ? result(ids, 1700000000000, 1700000020000) : result(ids, 1700003600000, 1700003630000);
  });
  await store.getState().refreshOTPs(['a', 'b', 'c']);
  assert.equal(remainingSeconds('a'), 20);
  moveWallClock(3600000);
  assert.equal(remainingSeconds('a'), 0);
  await store.getState().refreshOTPs(['a', 'b', 'c']);
  assert.deepEqual(calls, [['a', 'b', 'c'], ['a', 'b', 'c']]);
  assert.equal(remainingSeconds('a'), 30);
});

test('remaining seconds take the smaller of the monotonic and wall clock remainders and never go below zero', async t => {
  const { store, advance, moveWallClock, remainingSeconds } = fixture(t, async ids => result(ids));
  assert.equal(remainingSeconds('a'), 0);
  await store.getState().refreshOTPs(['a']);
  assert.equal(remainingSeconds('a'), 20);
  moveWallClock(-60000);
  advance(5000);
  assert.equal(remainingSeconds('a'), 15);
  moveWallClock(70000);
  assert.equal(remainingSeconds('a'), 10);
  advance(60000);
  assert.equal(remainingSeconds('a'), 0);
});

test('a codes error clears once no loaded account needs a code, including when the list is empty', async t => {
  let fail = true;
  const { store, advance } = fixture(t, async ids => {
    if (fail) throw new Error('offline');
    return result(ids);
  });
  await store.getState().refreshOTPs(['a']);
  assert.equal(store.getState().codesError, 'errors.generateOTPFailed');
  store.setState({ userPlatforms: [], total: 0 });
  await store.getState().refreshOTPs([], { force: true });
  assert.equal(store.getState().codesError, null);
  fail = true;
  store.setState({ userPlatforms: [{ id: 'a' }, { id: 'b' }], total: 2 });
  advance(5000);
  await store.getState().refreshOTPs(['a', 'b']);
  assert.equal(store.getState().codesError, 'errors.generateOTPFailed');
  store.setState({ undecryptable: new Set(['a', 'b']) });
  advance(5000);
  await store.getState().refreshOTPs(['a', 'b']);
  assert.equal(store.getState().codesError, null);
});

/** 构造带状态码与服务端消息的请求错误。 */
function httpError(status, message) {
  const config = { method: 'patch', url: '/test' };
  return new axios.AxiosError('Request failed', 'ERR_BAD_REQUEST', config, null,
    { config, data: { message }, status, statusText: 'test', headers: {} });
}

/** 加载带可控 update 的绑定 store，初始含 a、b、c 三项与 a 的验证码。 */
function updateFixture(t, update) {
  const env = setup(undefined, {
    '../services/api/user-platforms': { userPlatformsService: { update } },
    '../i18n': { __esModule: true, default: { t: key => key } },
  });
  t.after(() => env.cleanup());
  const store = env.loadModule('stores/user-platforms.store.ts').useUserPlatformsStore;
  const otp = { expiresAt: 1 };
  store.setState({ userPlatforms: ['a', 'b', 'c'].map(id => ({ id, platformId: id })), total: 3, otpData: new Map([['a', otp]]) });
  return { store, otp };
}

test('updating a binding replaces it in place and leaves the codes untouched', async t => {
  const calls = [];
  const { store, otp } = updateFixture(t, async (id, patch) => {
    calls.push([id, patch]);
    return { id, platformId: 'renamed' };
  });
  store.setState({ userPlatforms: store.getState().userPlatforms.map(item => ({ ...item, platform: { name: item.id } })) });
  const before = store.getState().otpData;
  const updated = await store.getState().updateUserPlatform('b', { platformId: 'renamed' });
  assert.deepEqual(calls, [['b', { platformId: 'renamed' }]]);
  assert.deepEqual(updated, { id: 'b', platformId: 'renamed' });
  assert.deepEqual(store.getState().userPlatforms.map(item => item.id), ['a', 'b', 'c']);
  assert.equal(store.getState().userPlatforms[1].platformId, 'renamed');
  assert.deepEqual(store.getState().userPlatforms[1].platform, { name: 'b' });
  assert.equal(store.getState().total, 3);
  assert.equal(store.getState().otpData, before);
  assert.equal(store.getState().otpData.get('a'), otp);
});

test('updating a missing binding removes it locally and rethrows', async t => {
  const failure = httpError(404, 'User platform not found');
  const { store } = updateFixture(t, async () => { throw failure; });
  await assert.rejects(store.getState().updateUserPlatform('a', { accountName: 'x' }), failure);
  assert.deepEqual(store.getState().userPlatforms.map(item => item.id), ['b', 'c']);
  assert.equal(store.getState().total, 2);
  assert.equal(store.getState().otpData.has('a'), false);
});

test('updating to a missing platform or hitting a conflict keeps the binding', async t => {
  for (const failure of [httpError(404, 'Platform not found'), httpError(409, 'conflict'), new Error('offline')]) {
    const { store, otp } = updateFixture(t, async () => { throw failure; });
    await assert.rejects(store.getState().updateUserPlatform('a', { platformId: 'p' }), failure);
    assert.deepEqual(store.getState().userPlatforms.map(item => item.id), ['a', 'b', 'c']);
    assert.equal(store.getState().total, 3);
    assert.equal(store.getState().otpData.get('a'), otp);
  }
});
