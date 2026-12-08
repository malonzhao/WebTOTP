const { test } = require('node:test');
const assert = require('node:assert/strict');
const { setup, settle, response, signedIn, jwtFor } = require('./auth-harness.cjs');

const FIVE_MINUTES = 5 * 60 * 1000;

/** 验证后本地窗口的时长，比服务端授权早 5 秒结束。 */
const WINDOW = FIVE_MINUTES - 5000;

/** 测试时钟的固定起点。 */
const CLOCK_BASE = Date.UTC(2026, 0, 1);

/** 可切换 visibilityState 并派发 visibilitychange 的 document 替身。 */
function createDocument() {
  const document = Object.assign(new EventTarget(), { visibilityState: 'visible', documentElement: { lang: '' } });
  document.setVisibility = state => {
    document.visibilityState = state;
    document.dispatchEvent(new Event('visibilitychange'));
  };
  return document;
}

/** 从固定起点叠加可拨快偏移量的时钟，拨快时不触发任何计时器。 */
function createClock() {
  const clock = { offset: 0 };
  const RealDate = Date;
  clock.Date = class extends RealDate {
    static now() { return CLOCK_BASE + clock.offset; }
  };
  clock.advance = ms => { clock.offset += ms; };
  clock.now = () => CLOCK_BASE + clock.offset;
  return clock;
}

/** 启用假计时器后启动一个已登录且安装了遮罩事件的标签页，并记录本标签页写入遮罩代数的次数。 */
function load(t, adapter = async config => response(config, null, 204)) {
  t.mock.timers.enable({ apis: ['setTimeout', 'setInterval'] });
  const document = createDocument();
  const clock = createClock();
  const env = setup(adapter, {}, { document, Date: clock.Date });
  const store = env.loadModule('stores/privacy.store.ts');
  const { usePrivacyStore, PRIVACY_MASK_KEY, WINDOW_DURATION_MS, GRANT_MARGIN_MS } = store;
  const events = env.loadModule('stores/privacy-events.ts');
  const { EXPIRY_CHECK_INTERVAL_MS } = events;
  const unregister = events.registerPrivacyEvents();
  t.after(() => { unregister(); env.cleanup(); });
  const broadcasts = [];
  const setItem = env.storage.setItem;
  env.storage.setItem = (key, value) => {
    if (key === PRIVACY_MASK_KEY) broadcasts.push(value);
    setItem(key, value);
  };
  signedIn(env);
  const privacy = () => usePrivacyStore.getState();
  /** 以测试时钟上 limit 毫秒后的卡片授权到期时刻显示卡片。 */
  const reveal = (id, limit = FIVE_MINUTES, extra = {}) => privacy().reveal(id, card(clock, id, limit, extra));
  const open = (grant = 'grant') => privacy().openWindow(grant);
  return { env, store, document, clock, privacy, reveal, open, usePrivacyStore, broadcasts, unregister, events, PRIVACY_MASK_KEY, WINDOW_DURATION_MS, GRANT_MARGIN_MS, EXPIRY_CHECK_INTERVAL_MS };
}

/** 构造一张卡片明文，卡片授权在测试时钟上 limit 毫秒后到期。 */
function card(clock, id, limit = FIVE_MINUTES, extra = {}) {
  return { accountName: `${id}@example.com`, token: '123456', expiresAt: 30000, cardGrant: `card-${id}`, cardDeadline: clock.now() + limit, ...extra };
}

test('displayAccount masks every account name with the same fixed text', t => {
  const env = setup(async () => ({}));
  t.after(() => env.cleanup());
  const { displayAccount, MASKED_ACCOUNT, MASKED_CODE } = env.loadModule('utils/privacy.ts');
  assert.equal(MASKED_ACCOUNT, '******');
  assert.deepEqual([...MASKED_CODE], ['***', '***']);
  assert.equal(displayAccount('alice@example.com', false), '******');
  assert.equal(displayAccount('a', false), '******');
  assert.equal(displayAccount('alice@example.com', true), 'alice@example.com');
});

/** 当前明文显示的卡片 id，按字母排序。 */
const shown = privacy => [...privacy().revealed].sort();

/** 当前存有明文的卡片 id，按字母排序。 */
const plainIds = privacy => [...privacy().plain.keys()].sort();

test('the dashboard starts with every card masked, no plain text, and no grant', t => {
  const { privacy, WINDOW_DURATION_MS, GRANT_MARGIN_MS } = load(t);
  assert.equal(WINDOW_DURATION_MS, FIVE_MINUTES);
  assert.equal(GRANT_MARGIN_MS, 5000);
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(plainIds(privacy), []);
  assert.equal(privacy().grant, null);
  assert.equal(privacy().windowOpen(), false);
});

test('revealing a card stores its plain text, shows only that card, replaces the set, and does not broadcast or open the window', t => {
  const { env, clock, privacy, reveal, broadcasts } = load(t);
  const before = privacy().revealed;
  reveal('a');
  assert.deepEqual(shown(privacy), ['a']);
  assert.deepEqual({ ...privacy().plain.get('a') }, card(clock, 'a'));
  assert.notEqual(privacy().revealed, before);
  assert.deepEqual([...before], []);
  const { isRevealed } = env.loadModule('stores/privacy.store.ts');
  assert.equal(isRevealed('a'), true);
  assert.equal(isRevealed('b'), false);
  assert.equal(privacy().windowOpen(), false);
  assert.deepEqual(broadcasts, []);
});

test('each card masks itself and drops its plain text at its own card grant deadline, without broadcasting or ending the window', t => {
  const { privacy, reveal, open, broadcasts } = load(t);
  open();
  reveal('a');
  t.mock.timers.tick(3 * 60 * 1000);
  reveal('b');
  t.mock.timers.tick(2 * 60 * 1000 - 1);
  assert.deepEqual(shown(privacy), ['a', 'b']);
  t.mock.timers.tick(1);
  assert.deepEqual(shown(privacy), ['b']);
  assert.deepEqual(plainIds(privacy), ['b']);
  t.mock.timers.tick(3 * 60 * 1000 - 1);
  assert.deepEqual(shown(privacy), ['b']);
  t.mock.timers.tick(1);
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(plainIds(privacy), []);
  assert.deepEqual(broadcasts, []);
});

test('the card limit follows the deadline given with the card, not a fixed five minutes', t => {
  const { privacy, reveal } = load(t);
  reveal('a', 90 * 1000);
  t.mock.timers.tick(90 * 1000 - 1);
  assert.deepEqual(shown(privacy), ['a']);
  t.mock.timers.tick(1);
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(plainIds(privacy), []);
  reveal('b', -1000);
  t.mock.timers.tick(0);
  assert.deepEqual(shown(privacy), []);
});

test('revealing a shown card again replaces its plain text and restarts only its own limit', t => {
  const { privacy, reveal, broadcasts } = load(t);
  reveal('a');
  reveal('b');
  t.mock.timers.tick(FIVE_MINUTES - 1000);
  reveal('a', FIVE_MINUTES, { token: '654321' });
  assert.equal(privacy().plain.get('a').token, '654321');
  t.mock.timers.tick(1000);
  assert.deepEqual(shown(privacy), ['a']);
  t.mock.timers.tick(FIVE_MINUTES - 1001);
  assert.deepEqual(shown(privacy), ['a']);
  t.mock.timers.tick(1);
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(broadcasts, []);
});

test('hiding one card masks it at once, drops its plain text, cancels its timer, and keeps the other cards and the window', t => {
  const { privacy, reveal, open, broadcasts } = load(t);
  open();
  reveal('a');
  reveal('b');
  privacy().hide('a');
  assert.deepEqual(shown(privacy), ['b']);
  assert.deepEqual(plainIds(privacy), ['b']);
  assert.equal(privacy().windowOpen(), true);
  const afterHide = privacy().revealed;
  privacy().hide('a');
  assert.equal(privacy().revealed, afterHide);
  reveal('a');
  t.mock.timers.tick(FIVE_MINUTES - 1);
  assert.deepEqual(shown(privacy), ['a', 'b']);
  privacy().hide('a');
  t.mock.timers.tick(FIVE_MINUTES);
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(broadcasts, []);
});

test('updating plain text changes only a shown card and ignores a code of an earlier step', t => {
  const { privacy, reveal } = load(t);
  reveal('a');
  privacy().updatePlain('a', { token: '222222', expiresAt: 60000 });
  assert.equal(privacy().plain.get('a').token, '222222');
  assert.equal(privacy().plain.get('a').cardGrant, 'card-a');
  const before = privacy().plain;
  privacy().updatePlain('a', { token: '111111', expiresAt: 30000 });
  assert.equal(privacy().plain, before);
  privacy().updatePlain('b', { token: '333333', expiresAt: 90000 });
  assert.deepEqual(plainIds(privacy), ['a']);
  privacy().updatePlain('a', { accountName: 'renamed' });
  assert.equal(privacy().plain.get('a').accountName, 'renamed');
  privacy().hide('a');
  privacy().updatePlain('a', { token: '444444', expiresAt: 120000 });
  assert.deepEqual(plainIds(privacy), []);
});

test('the verification window stores the grant until five seconds before the server grant expires, and opening it again restarts it', t => {
  const { clock, privacy, open, broadcasts } = load(t);
  open('first');
  assert.equal(privacy().windowOpen(), true);
  assert.deepEqual({ ...privacy().grant }, { value: 'first', expiresAt: clock.now() + WINDOW });
  t.mock.timers.tick(WINDOW - 1000);
  open('second');
  assert.equal(privacy().grant.value, 'second');
  t.mock.timers.tick(WINDOW - 1);
  assert.equal(privacy().windowOpen(), true);
  t.mock.timers.tick(1);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(privacy().grant, null);
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(broadcasts, []);
});

test('ending the window clears the grant and keeps shown cards', t => {
  const { privacy, reveal, open, broadcasts } = load(t);
  open();
  reveal('a');
  privacy().endWindow();
  assert.equal(privacy().grant, null);
  assert.equal(privacy().windowOpen(), false);
  assert.deepEqual(shown(privacy), ['a']);
  assert.deepEqual(plainIds(privacy), ['a']);
  const state = privacy();
  privacy().endWindow();
  assert.equal(privacy(), state);
  t.mock.timers.tick(WINDOW);
  assert.equal(privacy().grant, null);
  assert.deepEqual(broadcasts, []);
});

test('the window ending leaves shown cards to their own limits', t => {
  const { privacy, reveal, open } = load(t);
  open();
  t.mock.timers.tick(60 * 1000);
  reveal('a');
  t.mock.timers.tick(4 * 60 * 1000);
  assert.equal(privacy().windowOpen(), false);
  assert.deepEqual(shown(privacy), ['a']);
  t.mock.timers.tick(60 * 1000);
  assert.deepEqual(shown(privacy), []);
});

test('maskAll masks every card, drops all plain text, ends the window, cancels every timer, advances the generation, and broadcasts each time it is asked to', t => {
  const { env, store, privacy, reveal, open, broadcasts, PRIVACY_MASK_KEY } = load(t);
  const generation = store.maskGeneration();
  open();
  reveal('a');
  reveal('b');
  privacy().maskAll({ broadcast: true });
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(plainIds(privacy), []);
  assert.equal(privacy().grant, null);
  assert.equal(privacy().windowOpen(), false);
  assert.notEqual(store.maskGeneration(), generation);
  assert.equal(broadcasts.length, 1);
  assert.equal(env.storage.getItem(PRIVACY_MASK_KEY), broadcasts[0]);
  reveal('a');
  privacy().maskAll({ broadcast: true });
  assert.equal(broadcasts.length, 2);
  assert.notEqual(broadcasts[0], broadcasts[1]);
  reveal('b');
  const beforeQuiet = store.maskGeneration();
  privacy().maskAll({ broadcast: false });
  assert.deepEqual(shown(privacy), []);
  assert.notEqual(store.maskGeneration(), beforeQuiet);
  assert.equal(broadcasts.length, 2);
  const masked = privacy().revealed;
  privacy().maskAll({ broadcast: false });
  assert.equal(privacy().revealed, masked);
  reveal('c');
  t.mock.timers.tick(FIVE_MINUTES);
  assert.deepEqual(shown(privacy), []);
  assert.equal(broadcasts.length, 2);
});

test('the page becoming hidden masks every card, drops plain text, ends the window, and broadcasts, and becoming visible changes nothing', t => {
  const { document, privacy, reveal, open, broadcasts } = load(t);
  open();
  reveal('a');
  reveal('b');
  document.setVisibility('visible');
  assert.deepEqual(shown(privacy), ['a', 'b']);
  document.setVisibility('hidden');
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(plainIds(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(broadcasts.length, 1);
  t.mock.timers.tick(FIVE_MINUTES);
  assert.equal(broadcasts.length, 1);
  document.setVisibility('visible');
  assert.deepEqual(shown(privacy), []);
});

test('the page becoming hidden with only the window open ends it and broadcasts', t => {
  const { document, privacy, open, broadcasts } = load(t);
  open();
  document.setVisibility('hidden');
  assert.equal(privacy().windowOpen(), false);
  assert.equal(privacy().grant, null);
  assert.equal(broadcasts.length, 1);
});

test('a fully masked page with no window becoming hidden does not broadcast', t => {
  const { document, privacy, reveal, open, broadcasts } = load(t);
  document.setVisibility('hidden');
  reveal('a');
  privacy().hide('a');
  document.setVisibility('visible');
  document.setVisibility('hidden');
  open();
  t.mock.timers.tick(FIVE_MINUTES);
  document.setVisibility('visible');
  document.setVisibility('hidden');
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(broadcasts, []);
});

test('a mask broadcast from another tab masks every card, drops plain text, and ends the window without broadcasting again', t => {
  const { env, privacy, reveal, open, broadcasts, PRIVACY_MASK_KEY } = load(t);
  open();
  reveal('a');
  env.window.dispatchEvent(Object.assign(new Event('storage'), { key: 'unrelated', oldValue: null, newValue: 'x' }));
  assert.deepEqual(shown(privacy), ['a']);
  env.window.dispatchEvent(Object.assign(new Event('storage'), { key: PRIVACY_MASK_KEY, oldValue: null, newValue: 'other-tab' }));
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(plainIds(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  t.mock.timers.tick(FIVE_MINUTES);
  assert.deepEqual(broadcasts, []);
});

test('clearing the whole storage in another tab masks every card without broadcasting', t => {
  const { env, privacy, reveal, open, broadcasts } = load(t);
  open();
  reveal('a');
  env.window.dispatchEvent(Object.assign(new Event('storage'), { key: null, oldValue: null, newValue: null }));
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(plainIds(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  assert.deepEqual(broadcasts, []);
});

test('signing out masks every card, drops plain text, ends the window, and broadcasts', async t => {
  const { env, privacy, reveal, open, broadcasts } = load(t);
  env.useAuthStore.setState({ user: { id: 'user1' } });
  open();
  reveal('a');
  await env.useAuthStore.getState().logout();
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(plainIds(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(broadcasts.length, 1);
  t.mock.timers.tick(FIVE_MINUTES);
  assert.equal(broadcasts.length, 1);
});

test('a session that ends while the user is unknown masks every card and broadcasts', t => {
  const { env, privacy, reveal, open, broadcasts } = load(t);
  open();
  reveal('a');
  env.useAuthStore.getState().handleSessionEnded();
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(plainIds(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(broadcasts.length, 1);
});

test('a change of the known user masks every card and broadcasts', t => {
  const { env, privacy, reveal, open, broadcasts } = load(t);
  env.useAuthStore.setState({ user: { id: 'user1' } });
  open();
  reveal('a');
  env.useAuthStore.setState({ user: { id: 'user2' } });
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(plainIds(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(broadcasts.length, 1);
});

test('adopting tokens of another user masks every card and broadcasts', async t => {
  const adapter = async config => {
    if (config.url === '/users/profile') return response(config, { id: 'user2' });
    return response(config, { data: [], total: 0, hasMore: false });
  };
  const { env, privacy, reveal, open, broadcasts } = load(t, adapter);
  env.useAuthStore.setState({ tokens: { accessToken: jwtFor('user1'), refreshToken: 'r1' }, user: { id: 'user1' } });
  open();
  reveal('a');
  await env.useAuthStore.getState().adoptTokens({ accessToken: jwtFor('user2'), refreshToken: 'r2' });
  await settle();
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(plainIds(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  assert.ok(broadcasts.length >= 1);
});

test('tokens of another user mask even when the local user is unknown', t => {
  const { env, privacy, reveal, open, broadcasts } = load(t);
  env.useAuthStore.setState({ tokens: { accessToken: jwtFor('user1'), refreshToken: 'r1' }, user: null });
  open();
  reveal('a');
  env.useAuthStore.setState({ tokens: { accessToken: jwtFor('user2'), refreshToken: 'r2' } });
  assert.deepEqual(shown(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(broadcasts.length, 1);
});

test('refreshed tokens, a renamed user, and a loaded profile of the same user keep shown cards and the window', t => {
  const { env, privacy, reveal, open, broadcasts } = load(t);
  env.useAuthStore.setState({ tokens: { accessToken: jwtFor('user1'), refreshToken: 'r1' }, user: null });
  open();
  reveal('a');
  env.useAuthStore.setState({ user: { id: 'user1', username: 'alice' } });
  env.useAuthStore.setState({ tokens: { accessToken: jwtFor('user1', 'rotated'), refreshToken: 'r2' } });
  env.useAuthStore.setState({ user: { id: 'user1', username: 'alice2' } });
  assert.deepEqual(shown(privacy), ['a']);
  assert.deepEqual(plainIds(privacy), ['a']);
  assert.equal(privacy().windowOpen(), true);
  assert.deepEqual(broadcasts, []);
});

test('unregistering stops reacting to visibility, storage, and session events', t => {
  const { env, document, privacy, reveal, open, broadcasts, unregister, PRIVACY_MASK_KEY } = load(t);
  unregister();
  open();
  reveal('a');
  document.setVisibility('hidden');
  env.window.dispatchEvent(Object.assign(new Event('storage'), { key: PRIVACY_MASK_KEY, oldValue: null, newValue: 'other-tab' }));
  env.useAuthStore.getState().handleSessionEnded();
  assert.deepEqual(shown(privacy), ['a']);
  assert.equal(privacy().windowOpen(), true);
  assert.deepEqual(broadcasts, []);
});

/** 派发窗口重新获得焦点的事件。 */
const focus = env => env.window.dispatchEvent(new Event('focus'));

test('a card shown before the computer slept is masked when the page becomes visible again, even though its timer has not fired', t => {
  const { env, document, clock, privacy, reveal, open, broadcasts, PRIVACY_MASK_KEY } = load(t);
  open();
  reveal('a');
  clock.advance(3 * 60 * 1000);
  reveal('b');
  clock.advance(2 * 60 * 1000);
  assert.deepEqual(shown(privacy), ['a', 'b']);
  document.setVisibility('visible');
  assert.deepEqual(shown(privacy), ['b']);
  assert.deepEqual(plainIds(privacy), ['b']);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(privacy().grant, null);
  assert.deepEqual(broadcasts, []);
  assert.equal(env.storage.getItem(PRIVACY_MASK_KEY), null);
  t.mock.timers.tick(FIVE_MINUTES - 1);
  assert.deepEqual(shown(privacy), ['b']);
  t.mock.timers.tick(1);
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(broadcasts, []);
});

test('regaining focus masks only the cards past their limit and ends the window only once it has expired', t => {
  const { env, clock, privacy, reveal, open, broadcasts } = load(t);
  reveal('a');
  clock.advance(60 * 1000);
  open();
  const grant = privacy().grant;
  reveal('b');
  clock.advance(4 * 60 * 1000);
  focus(env);
  assert.deepEqual(shown(privacy), ['b']);
  assert.equal(privacy().windowOpen(), true);
  assert.equal(privacy().grant, grant);
  clock.advance(WINDOW - 4 * 60 * 1000);
  focus(env);
  assert.deepEqual(shown(privacy), ['b']);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(privacy().grant, null);
  clock.advance(FIVE_MINUTES - WINDOW);
  focus(env);
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(plainIds(privacy), []);
  assert.deepEqual(broadcasts, []);
});

test('becoming visible or regaining focus before any limit changes nothing', t => {
  const { env, document, clock, privacy, reveal, open, broadcasts } = load(t);
  open();
  reveal('a');
  clock.advance(WINDOW - 1);
  const revealed = privacy().revealed;
  const grant = privacy().grant;
  document.setVisibility('visible');
  focus(env);
  assert.equal(privacy().revealed, revealed);
  assert.equal(privacy().grant, grant);
  assert.equal(privacy().windowOpen(), true);
  assert.deepEqual(broadcasts, []);
});

test('hiding a card and masking every card drop their limits, so a later check changes nothing', t => {
  const { env, clock, privacy, reveal } = load(t);
  reveal('a');
  privacy().hide('a');
  reveal('b');
  privacy().maskAll({ broadcast: false });
  const revealed = privacy().revealed;
  clock.advance(FIVE_MINUTES);
  focus(env);
  assert.equal(privacy().revealed, revealed);
  assert.deepEqual(shown(privacy), []);
});

test('unregistering stops checking limits on visibility, focus, and the interval', t => {
  const { env, document, clock, privacy, reveal, open, unregister, EXPIRY_CHECK_INTERVAL_MS } = load(t);
  open();
  reveal('a');
  unregister();
  clock.advance(FIVE_MINUTES);
  document.setVisibility('visible');
  focus(env);
  t.mock.timers.tick(EXPIRY_CHECK_INTERVAL_MS);
  assert.deepEqual(shown(privacy), ['a']);
  assert.notEqual(privacy().grant, null);
});

test('a check once a second masks the cards past their limit and ends an expired window although their timers have not fired, without broadcasting', t => {
  const { env, clock, privacy, reveal, open, broadcasts, PRIVACY_MASK_KEY, EXPIRY_CHECK_INTERVAL_MS } = load(t);
  assert.equal(EXPIRY_CHECK_INTERVAL_MS, 1000);
  open();
  reveal('a');
  clock.advance(60 * 1000);
  reveal('b');
  clock.advance(4 * 60 * 1000);
  t.mock.timers.tick(EXPIRY_CHECK_INTERVAL_MS - 1);
  assert.deepEqual(shown(privacy), ['a', 'b']);
  assert.notEqual(privacy().grant, null);
  t.mock.timers.tick(1);
  assert.deepEqual(shown(privacy), ['b']);
  assert.deepEqual(plainIds(privacy), ['b']);
  assert.equal(privacy().grant, null);
  clock.advance(60 * 1000 - 1);
  t.mock.timers.tick(EXPIRY_CHECK_INTERVAL_MS);
  assert.deepEqual(shown(privacy), ['b']);
  clock.advance(1);
  t.mock.timers.tick(EXPIRY_CHECK_INTERVAL_MS);
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(broadcasts, []);
  assert.equal(env.storage.getItem(PRIVACY_MASK_KEY), null);
});

test('the check runs only while a card is shown or the window is open, and starts again with the next card or window', t => {
  const { clock, privacy, reveal, open, usePrivacyStore, unregister, EXPIRY_CHECK_INTERVAL_MS } = load(t);
  let checks = 0;
  const expireDue = privacy().expireDue;
  usePrivacyStore.setState({ expireDue: () => { checks += 1; expireDue(); } });
  const idle = 10 * EXPIRY_CHECK_INTERVAL_MS;
  t.mock.timers.tick(idle);
  assert.equal(checks, 0);
  reveal('a');
  t.mock.timers.tick(3 * EXPIRY_CHECK_INTERVAL_MS);
  assert.equal(checks, 3);
  privacy().hide('a');
  t.mock.timers.tick(idle);
  assert.equal(checks, 3);
  open();
  t.mock.timers.tick(EXPIRY_CHECK_INTERVAL_MS);
  assert.equal(checks, 4);
  clock.advance(FIVE_MINUTES);
  t.mock.timers.tick(EXPIRY_CHECK_INTERVAL_MS);
  assert.equal(checks, 5);
  assert.equal(privacy().grant, null);
  t.mock.timers.tick(idle);
  assert.equal(checks, 5);
  reveal('b');
  privacy().maskAll({ broadcast: false });
  t.mock.timers.tick(idle);
  assert.equal(checks, 5);
  reveal('c');
  t.mock.timers.tick(FIVE_MINUTES);
  assert.deepEqual(shown(privacy), []);
  const afterLimit = checks;
  t.mock.timers.tick(idle);
  assert.equal(checks, afterLimit);
  reveal('d');
  unregister();
  t.mock.timers.tick(idle);
  assert.equal(checks, afterLimit);
});
