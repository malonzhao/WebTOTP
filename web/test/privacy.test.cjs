const { test } = require('node:test');
const assert = require('node:assert/strict');
const { setup, settle, response, signedIn, jwtFor } = require('./auth-harness.cjs');

const FIVE_MINUTES = 5 * 60 * 1000;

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
  return clock;
}

/** 启用假计时器后启动一个已登录且安装了遮罩事件的标签页，并记录本标签页写入遮罩代数的次数。 */
function load(t, adapter = async config => response(config, null, 204)) {
  t.mock.timers.enable({ apis: ['setTimeout', 'setInterval'] });
  const document = createDocument();
  const clock = createClock();
  const env = setup(adapter, {}, { document, Date: clock.Date });
  const { usePrivacyStore, PRIVACY_MASK_KEY, REVEAL_DURATION_MS, WINDOW_DURATION_MS } = env.loadModule('stores/privacy.store.ts');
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
  return { env, document, clock, privacy, usePrivacyStore, broadcasts, unregister, events, PRIVACY_MASK_KEY, REVEAL_DURATION_MS, WINDOW_DURATION_MS, EXPIRY_CHECK_INTERVAL_MS };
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

test('the dashboard starts with every card masked and no window', t => {
  const { privacy, REVEAL_DURATION_MS, WINDOW_DURATION_MS } = load(t);
  assert.equal(REVEAL_DURATION_MS, FIVE_MINUTES);
  assert.equal(WINDOW_DURATION_MS, FIVE_MINUTES);
  assert.deepEqual(shown(privacy), []);
  assert.equal(privacy().windowEndsAt, null);
  assert.equal(privacy().windowOpen(), false);
});

test('revealing a card shows only that card, replaces the set, and does not broadcast or open the window', t => {
  const { env, privacy, broadcasts } = load(t);
  const before = privacy().revealed;
  privacy().reveal('a');
  assert.deepEqual(shown(privacy), ['a']);
  assert.notEqual(privacy().revealed, before);
  assert.deepEqual([...before], []);
  const { isRevealed } = env.loadModule('stores/privacy.store.ts');
  assert.equal(isRevealed('a'), true);
  assert.equal(isRevealed('b'), false);
  assert.equal(privacy().windowOpen(), false);
  assert.deepEqual(broadcasts, []);
});

test('each card masks itself five minutes after it was shown, without broadcasting or ending the window', t => {
  const { privacy, broadcasts } = load(t);
  privacy().openWindow();
  privacy().reveal('a');
  t.mock.timers.tick(3 * 60 * 1000);
  privacy().reveal('b');
  t.mock.timers.tick(2 * 60 * 1000 - 1);
  assert.deepEqual(shown(privacy), ['a', 'b']);
  t.mock.timers.tick(1);
  assert.deepEqual(shown(privacy), ['b']);
  t.mock.timers.tick(3 * 60 * 1000 - 1);
  assert.deepEqual(shown(privacy), ['b']);
  t.mock.timers.tick(1);
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(broadcasts, []);
});

test('revealing a shown card again restarts only its own limit', t => {
  const { privacy, broadcasts } = load(t);
  privacy().reveal('a');
  privacy().reveal('b');
  t.mock.timers.tick(FIVE_MINUTES - 1000);
  privacy().reveal('a');
  t.mock.timers.tick(1000);
  assert.deepEqual(shown(privacy), ['a']);
  t.mock.timers.tick(FIVE_MINUTES - 1001);
  assert.deepEqual(shown(privacy), ['a']);
  t.mock.timers.tick(1);
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(broadcasts, []);
});

test('hiding one card masks it at once, cancels its timer, and keeps the other cards and the window', t => {
  const { privacy, broadcasts } = load(t);
  privacy().openWindow();
  privacy().reveal('a');
  privacy().reveal('b');
  privacy().hide('a');
  assert.deepEqual(shown(privacy), ['b']);
  assert.equal(privacy().windowOpen(), true);
  const afterHide = privacy().revealed;
  privacy().hide('a');
  assert.equal(privacy().revealed, afterHide);
  privacy().reveal('a');
  t.mock.timers.tick(FIVE_MINUTES - 1);
  assert.deepEqual(shown(privacy), ['a', 'b']);
  privacy().hide('a');
  t.mock.timers.tick(FIVE_MINUTES);
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(broadcasts, []);
});

test('the verification window opens for five minutes and opening it again restarts it', t => {
  const { privacy, broadcasts } = load(t);
  privacy().openWindow();
  assert.equal(privacy().windowOpen(), true);
  assert.notEqual(privacy().windowEndsAt, null);
  t.mock.timers.tick(FIVE_MINUTES - 1000);
  privacy().openWindow();
  t.mock.timers.tick(FIVE_MINUTES - 1);
  assert.equal(privacy().windowOpen(), true);
  t.mock.timers.tick(1);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(privacy().windowEndsAt, null);
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(broadcasts, []);
});

test('the window ending leaves shown cards to their own limits', t => {
  const { privacy } = load(t);
  privacy().openWindow();
  t.mock.timers.tick(60 * 1000);
  privacy().reveal('a');
  t.mock.timers.tick(4 * 60 * 1000);
  assert.equal(privacy().windowOpen(), false);
  assert.deepEqual(shown(privacy), ['a']);
  t.mock.timers.tick(60 * 1000);
  assert.deepEqual(shown(privacy), []);
});

test('maskAll masks every card, ends the window, cancels every timer, and broadcasts a new generation each time it is asked to', t => {
  const { env, privacy, broadcasts, PRIVACY_MASK_KEY } = load(t);
  privacy().openWindow();
  privacy().reveal('a');
  privacy().reveal('b');
  privacy().maskAll({ broadcast: true });
  assert.deepEqual(shown(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(broadcasts.length, 1);
  assert.equal(env.storage.getItem(PRIVACY_MASK_KEY), broadcasts[0]);
  privacy().reveal('a');
  privacy().maskAll({ broadcast: true });
  assert.equal(broadcasts.length, 2);
  assert.notEqual(broadcasts[0], broadcasts[1]);
  privacy().reveal('b');
  privacy().maskAll({ broadcast: false });
  assert.deepEqual(shown(privacy), []);
  assert.equal(broadcasts.length, 2);
  const masked = privacy().revealed;
  privacy().maskAll({ broadcast: false });
  assert.equal(privacy().revealed, masked);
  privacy().reveal('c');
  t.mock.timers.tick(FIVE_MINUTES);
  assert.deepEqual(shown(privacy), []);
  assert.equal(broadcasts.length, 2);
});

test('the page becoming hidden masks every card, ends the window, and broadcasts, and becoming visible changes nothing', t => {
  const { document, privacy, broadcasts } = load(t);
  privacy().openWindow();
  privacy().reveal('a');
  privacy().reveal('b');
  document.setVisibility('visible');
  assert.deepEqual(shown(privacy), ['a', 'b']);
  document.setVisibility('hidden');
  assert.deepEqual(shown(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(broadcasts.length, 1);
  t.mock.timers.tick(FIVE_MINUTES);
  assert.equal(broadcasts.length, 1);
  document.setVisibility('visible');
  assert.deepEqual(shown(privacy), []);
});

test('the page becoming hidden with only the window open ends it and broadcasts', t => {
  const { document, privacy, broadcasts } = load(t);
  privacy().openWindow();
  document.setVisibility('hidden');
  assert.equal(privacy().windowOpen(), false);
  assert.equal(broadcasts.length, 1);
});

test('a fully masked page with no window becoming hidden does not broadcast', t => {
  const { document, privacy, broadcasts } = load(t);
  document.setVisibility('hidden');
  privacy().reveal('a');
  privacy().hide('a');
  document.setVisibility('visible');
  document.setVisibility('hidden');
  privacy().openWindow();
  t.mock.timers.tick(FIVE_MINUTES);
  document.setVisibility('visible');
  document.setVisibility('hidden');
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(broadcasts, []);
});

test('a mask broadcast from another tab masks every card and ends the window without broadcasting again', t => {
  const { env, privacy, broadcasts, PRIVACY_MASK_KEY } = load(t);
  privacy().openWindow();
  privacy().reveal('a');
  env.window.dispatchEvent(Object.assign(new Event('storage'), { key: 'unrelated', oldValue: null, newValue: 'x' }));
  assert.deepEqual(shown(privacy), ['a']);
  env.window.dispatchEvent(Object.assign(new Event('storage'), { key: PRIVACY_MASK_KEY, oldValue: null, newValue: 'other-tab' }));
  assert.deepEqual(shown(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  t.mock.timers.tick(FIVE_MINUTES);
  assert.deepEqual(broadcasts, []);
});

test('clearing the whole storage in another tab masks every card without broadcasting', t => {
  const { env, privacy, broadcasts } = load(t);
  privacy().openWindow();
  privacy().reveal('a');
  env.window.dispatchEvent(Object.assign(new Event('storage'), { key: null, oldValue: null, newValue: null }));
  assert.deepEqual(shown(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  assert.deepEqual(broadcasts, []);
});

test('signing out masks every card, ends the window, and broadcasts', async t => {
  const { env, privacy, broadcasts } = load(t);
  env.useAuthStore.setState({ user: { id: 'user1' } });
  privacy().openWindow();
  privacy().reveal('a');
  await env.useAuthStore.getState().logout();
  assert.deepEqual(shown(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(broadcasts.length, 1);
  t.mock.timers.tick(FIVE_MINUTES);
  assert.equal(broadcasts.length, 1);
});

test('a session that ends while the user is unknown masks every card and broadcasts', t => {
  const { env, privacy, broadcasts } = load(t);
  privacy().openWindow();
  privacy().reveal('a');
  env.useAuthStore.getState().handleSessionEnded();
  assert.deepEqual(shown(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(broadcasts.length, 1);
});

test('a change of the known user masks every card and broadcasts', t => {
  const { env, privacy, broadcasts } = load(t);
  env.useAuthStore.setState({ user: { id: 'user1' } });
  privacy().openWindow();
  privacy().reveal('a');
  env.useAuthStore.setState({ user: { id: 'user2' } });
  assert.deepEqual(shown(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(broadcasts.length, 1);
});

test('adopting tokens of another user masks every card and broadcasts', async t => {
  const adapter = async config => {
    if (config.url === '/users/profile') return response(config, { id: 'user2' });
    return response(config, { data: [], total: 0, hasMore: false });
  };
  const { env, privacy, broadcasts } = load(t, adapter);
  env.useAuthStore.setState({ tokens: { accessToken: jwtFor('user1'), refreshToken: 'r1' }, user: { id: 'user1' } });
  privacy().openWindow();
  privacy().reveal('a');
  await env.useAuthStore.getState().adoptTokens({ accessToken: jwtFor('user2'), refreshToken: 'r2' });
  await settle();
  assert.deepEqual(shown(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  assert.ok(broadcasts.length >= 1);
});

test('tokens of another user mask even when the local user is unknown', t => {
  const { env, privacy, broadcasts } = load(t);
  env.useAuthStore.setState({ tokens: { accessToken: jwtFor('user1'), refreshToken: 'r1' }, user: null });
  privacy().openWindow();
  privacy().reveal('a');
  env.useAuthStore.setState({ tokens: { accessToken: jwtFor('user2'), refreshToken: 'r2' } });
  assert.deepEqual(shown(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(broadcasts.length, 1);
});

test('refreshed tokens, a renamed user, and a loaded profile of the same user keep shown cards and the window', t => {
  const { env, privacy, broadcasts } = load(t);
  env.useAuthStore.setState({ tokens: { accessToken: jwtFor('user1'), refreshToken: 'r1' }, user: null });
  privacy().openWindow();
  privacy().reveal('a');
  env.useAuthStore.setState({ user: { id: 'user1', username: 'alice' } });
  env.useAuthStore.setState({ tokens: { accessToken: jwtFor('user1', 'rotated'), refreshToken: 'r2' } });
  env.useAuthStore.setState({ user: { id: 'user1', username: 'alice2' } });
  assert.deepEqual(shown(privacy), ['a']);
  assert.equal(privacy().windowOpen(), true);
  assert.deepEqual(broadcasts, []);
});

test('unregistering stops reacting to visibility, storage, and session events', t => {
  const { env, document, privacy, broadcasts, unregister, PRIVACY_MASK_KEY } = load(t);
  unregister();
  privacy().openWindow();
  privacy().reveal('a');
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
  const { env, document, clock, privacy, broadcasts, PRIVACY_MASK_KEY } = load(t);
  privacy().openWindow();
  privacy().reveal('a');
  clock.advance(3 * 60 * 1000);
  privacy().reveal('b');
  clock.advance(2 * 60 * 1000);
  assert.deepEqual(shown(privacy), ['a', 'b']);
  document.setVisibility('visible');
  assert.deepEqual(shown(privacy), ['b']);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(privacy().windowEndsAt, null);
  assert.deepEqual(broadcasts, []);
  assert.equal(env.storage.getItem(PRIVACY_MASK_KEY), null);
  t.mock.timers.tick(FIVE_MINUTES - 1);
  assert.deepEqual(shown(privacy), ['b']);
  t.mock.timers.tick(1);
  assert.deepEqual(shown(privacy), []);
  assert.deepEqual(broadcasts, []);
});

test('regaining focus masks only the cards past their limit and ends the window only once it has expired', t => {
  const { env, clock, privacy, broadcasts } = load(t);
  privacy().reveal('a');
  clock.advance(60 * 1000);
  privacy().openWindow();
  const windowEndsAt = privacy().windowEndsAt;
  privacy().reveal('b');
  clock.advance(4 * 60 * 1000);
  focus(env);
  assert.deepEqual(shown(privacy), ['b']);
  assert.equal(privacy().windowOpen(), true);
  assert.equal(privacy().windowEndsAt, windowEndsAt);
  clock.advance(60 * 1000);
  focus(env);
  assert.deepEqual(shown(privacy), []);
  assert.equal(privacy().windowOpen(), false);
  assert.equal(privacy().windowEndsAt, null);
  assert.deepEqual(broadcasts, []);
});

test('becoming visible or regaining focus before any limit changes nothing', t => {
  const { env, document, clock, privacy, broadcasts } = load(t);
  privacy().openWindow();
  privacy().reveal('a');
  clock.advance(FIVE_MINUTES - 1);
  const revealed = privacy().revealed;
  const windowEndsAt = privacy().windowEndsAt;
  document.setVisibility('visible');
  focus(env);
  assert.equal(privacy().revealed, revealed);
  assert.equal(privacy().windowEndsAt, windowEndsAt);
  assert.equal(privacy().windowOpen(), true);
  assert.deepEqual(broadcasts, []);
});

test('hiding a card and masking every card drop their limits, so a later check changes nothing', t => {
  const { env, clock, privacy } = load(t);
  privacy().reveal('a');
  privacy().hide('a');
  privacy().reveal('b');
  privacy().maskAll({ broadcast: false });
  const revealed = privacy().revealed;
  clock.advance(FIVE_MINUTES);
  focus(env);
  assert.equal(privacy().revealed, revealed);
  assert.deepEqual(shown(privacy), []);
});

test('unregistering stops checking limits on visibility, focus, and the interval', t => {
  const { env, document, clock, privacy, unregister, EXPIRY_CHECK_INTERVAL_MS } = load(t);
  privacy().openWindow();
  privacy().reveal('a');
  unregister();
  clock.advance(FIVE_MINUTES);
  document.setVisibility('visible');
  focus(env);
  t.mock.timers.tick(EXPIRY_CHECK_INTERVAL_MS);
  assert.deepEqual(shown(privacy), ['a']);
  assert.notEqual(privacy().windowEndsAt, null);
});

test('a check once a second masks the cards past their limit and ends an expired window although their timers have not fired, without broadcasting', t => {
  const { env, clock, privacy, broadcasts, PRIVACY_MASK_KEY, EXPIRY_CHECK_INTERVAL_MS } = load(t);
  assert.equal(EXPIRY_CHECK_INTERVAL_MS, 1000);
  privacy().openWindow();
  privacy().reveal('a');
  clock.advance(60 * 1000);
  privacy().reveal('b');
  clock.advance(4 * 60 * 1000);
  t.mock.timers.tick(EXPIRY_CHECK_INTERVAL_MS - 1);
  assert.deepEqual(shown(privacy), ['a', 'b']);
  assert.notEqual(privacy().windowEndsAt, null);
  t.mock.timers.tick(1);
  assert.deepEqual(shown(privacy), ['b']);
  assert.equal(privacy().windowEndsAt, null);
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
  const { clock, privacy, usePrivacyStore, unregister, EXPIRY_CHECK_INTERVAL_MS } = load(t);
  let checks = 0;
  const expireDue = privacy().expireDue;
  usePrivacyStore.setState({ expireDue: () => { checks += 1; expireDue(); } });
  const idle = 10 * EXPIRY_CHECK_INTERVAL_MS;
  t.mock.timers.tick(idle);
  assert.equal(checks, 0);
  privacy().reveal('a');
  t.mock.timers.tick(3 * EXPIRY_CHECK_INTERVAL_MS);
  assert.equal(checks, 3);
  privacy().hide('a');
  t.mock.timers.tick(idle);
  assert.equal(checks, 3);
  privacy().openWindow();
  t.mock.timers.tick(EXPIRY_CHECK_INTERVAL_MS);
  assert.equal(checks, 4);
  clock.advance(FIVE_MINUTES);
  t.mock.timers.tick(EXPIRY_CHECK_INTERVAL_MS);
  assert.equal(checks, 5);
  assert.equal(privacy().windowEndsAt, null);
  t.mock.timers.tick(idle);
  assert.equal(checks, 5);
  privacy().reveal('b');
  privacy().maskAll({ broadcast: false });
  t.mock.timers.tick(idle);
  assert.equal(checks, 5);
  privacy().reveal('c');
  t.mock.timers.tick(FIVE_MINUTES);
  assert.deepEqual(shown(privacy), []);
  const afterLimit = checks;
  t.mock.timers.tick(idle);
  assert.equal(checks, afterLimit);
  privacy().reveal('d');
  unregister();
  t.mock.timers.tick(idle);
  assert.equal(checks, afterLimit);
});
