const { test } = require('node:test');
const assert = require('node:assert/strict');
const axios = require('axios');
const { setup } = require('./auth-harness.cjs');

/** 构造带响应状态码、响应体与响应头的请求错误。 */
function httpError(status, data = {}, headers = {}) {
  const config = { method: 'post', url: '/test' };
  return new axios.AxiosError('Request failed', 'ERR_BAD_REQUEST', config, null,
    { config, data, status, statusText: 'test', headers });
}

/** 构造没有收到响应的网络错误。 */
const networkError = () => new axios.AxiosError('Network Error', 'ERR_NETWORK', { method: 'get', url: '/test' }, {});

/** 加载错误映射模块，返回映射函数、翻译函数与 ServerUnavailableError。 */
function load(t) {
  const env = setup();
  t.after(() => env.cleanup());
  const { describeApiError } = env.loadModule('services/api/errors.ts');
  const { ServerUnavailableError } = env.loadModule('services/api/client.ts');
  const describe = (operation, error) => JSON.parse(JSON.stringify(describeApiError(operation, error)));
  const text = (operation, error) => {
    const { key, params } = describeApiError(operation, error);
    return env.i18n.t(key, params);
  };
  return { env, describe, text, ServerUnavailableError };
}

/** 全部操作及其兜底 i18n 键。 */
const fallbacks = {
  login: 'auth.loginFailed',
  loadProfile: 'errors.loadProfileFailed',
  changePassword: 'errors.updatePasswordFailed',
  changeUsername: 'errors.updateUsernameFailed',
  loadPlatforms: 'errors.loadPlatformsFailed',
  createPlatform: 'errors.createPlatformFailed',
  updatePlatform: 'errors.updatePlatformFailed',
  deletePlatform: 'errors.deletePlatformFailed',
  loadBindings: 'errors.loadUserPlatformsFailed',
  loadMoreBindings: 'errors.loadMoreFailed',
  createBinding: 'errors.createUserPlatformFailed',
  updateBinding: 'errors.updateUserPlatformFailed',
  deleteBinding: 'errors.deleteUserPlatformFailed',
  generateCodes: 'errors.generateOTPFailed',
  setSecondaryPasswordWithPassword: 'errors.setSecondaryPasswordFailed',
  setSecondaryPasswordWithSecondaryPassword: 'errors.setSecondaryPasswordFailed',
  clearSecondaryPassword: 'errors.clearSecondaryPasswordFailed',
  verifySecondaryPassword: 'errors.verifySecondaryPasswordFailed',
};

test('deleting a platform that is still in use maps 409 to platforms.inUse', t => {
  const { describe } = load(t);
  assert.deepEqual(describe('deletePlatform', httpError(409, { message: 'Platform is in use by one or more accounts' })), { key: 'platforms.inUse' });
});

test('Error messages are localized: a duplicate platform is named in Simplified Chinese', async t => {
  const { env, describe, text } = load(t);
  const failure = httpError(409, { message: 'Platform already exists' });
  assert.deepEqual(describe('createPlatform', failure), { key: 'errors.platformExists' });
  assert.deepEqual(describe('updatePlatform', failure), { key: 'errors.platformExists' });
  await env.i18n.changeLanguage('zh-CN');
  assert.equal(text('createPlatform', failure), '该平台名称已被使用，请换一个名称。');
});

test('a 401 from a password change means the current password is wrong', t => {
  const { describe } = load(t);
  assert.deepEqual(describe('changePassword', httpError(401, { message: 'Invalid current password' })), { key: 'auth.currentPasswordIncorrect' });
});

test('other known statuses of each operation map to their own messages', t => {
  const { describe } = load(t);
  const cases = [
    ['changePassword', 400, 'errors.newPasswordRejected'],
    ['changeUsername', 409, 'errors.usernameTaken'],
    ['updatePlatform', 404, 'errors.platformNotFound'],
    ['deletePlatform', 404, 'errors.platformNotFound'],
    ['createBinding', 400, 'errors.secretRejected'],
    ['createBinding', 404, 'errors.platformNotFound'],
    ['createBinding', 409, 'errors.bindingExists'],
    ['deleteBinding', 404, 'errors.bindingNotFound'],
  ];
  for (const [operation, status, key] of cases) {
    assert.deepEqual(describe(operation, httpError(status, { message: 'English server text' })), { key }, `${operation} ${status}`);
  }
});

test('Error messages are localized: a list message yields the localized fallback, not the joined list', async t => {
  const { env, describe, text } = load(t);
  const failure = httpError(400, { message: ['name must be a string', 'name should not be empty'] });
  assert.deepEqual(describe('createPlatform', failure), { key: 'errors.createPlatformFailed' });
  assert.deepEqual(describe('login', failure), { key: 'auth.loginFailed' });
  await env.i18n.changeLanguage('zh-TW');
  const shown = text('updatePlatform', failure);
  assert.equal(shown, env.i18n.t('errors.updatePlatformFailed'));
  assert.equal(shown.includes('name'), false);
});

test('a request without a response maps to the network error for every operation', t => {
  const { describe, ServerUnavailableError } = load(t);
  for (const operation of Object.keys(fallbacks)) {
    assert.deepEqual(describe(operation, networkError()), { key: 'errors.networkError' }, operation);
  }
  assert.deepEqual(describe('loadBindings', new ServerUnavailableError(networkError())), { key: 'errors.networkError' });
});

test('unknown statuses and non-HTTP errors fall back to the operation message', t => {
  const { describe, ServerUnavailableError } = load(t);
  for (const [operation, key] of Object.entries(fallbacks)) {
    assert.deepEqual(describe(operation, httpError(418, { message: 'I am a teapot' })), { key }, `${operation} 418`);
    assert.deepEqual(describe(operation, httpError(500, { message: 'Internal server error' })), { key }, `${operation} 500`);
    assert.deepEqual(describe(operation, new Error('offline')), { key }, `${operation} plain error`);
  }
  assert.deepEqual(describe('loadBindings', new ServerUnavailableError(httpError(503))), { key: 'errors.loadUserPlatformsFailed' });
  assert.deepEqual(describe('deleteBinding', httpError(409)), { key: 'errors.deleteUserPlatformFailed' });
});

test('a login 401 shows the server message, which the server localizes', t => {
  const { describe, text } = load(t);
  const failure = httpError(401, { message: '用户名或密码错误' });
  assert.deepEqual(describe('login', failure), { key: 'errors.serverMessage', params: { message: '用户名或密码错误' } });
  assert.equal(text('login', failure), '用户名或密码错误');
  assert.deepEqual(describe('login', httpError(401, { message: '  ' })), { key: 'auth.loginFailed' });
  assert.deepEqual(describe('login', httpError(401)), { key: 'auth.loginFailed' });
});

test('a login 429 shows the wait from Retry-After, otherwise the server message', async t => {
  const { env, text } = load(t);
  assert.equal(text('login', httpError(429, { message: 'Too many requests' }, { 'retry-after': '30' })),
    'Too many login attempts. Please try again in 30 seconds.');
  assert.equal(text('login', httpError(429, { message: 'Too many requests' }, { 'Retry-After': '90' })),
    'Too many login attempts. Please try again in 2 minutes.');
  assert.equal(text('login', httpError(429, { message: 'Too many requests' }, { 'retry-after': 'soon' })), 'Too many requests');
  assert.equal(text('login', httpError(429, {}, {})), env.i18n.t('auth.loginFailed'));
  await env.i18n.changeLanguage('zh-TW');
  assert.equal(text('login', httpError(429, {}, { 'retry-after': '30' })), '登入嘗試次數過多，請於 30 秒後重試。');
});

test('the 401 and 429 server messages are only shown for login', t => {
  const { describe } = load(t);
  assert.deepEqual(describe('changeUsername', httpError(401, { message: 'Invalid token' })), { key: 'errors.updateUsernameFailed' });
  assert.deepEqual(describe('loadPlatforms', httpError(429, { message: 'Too many requests' }, { 'retry-after': '30' })), { key: 'errors.loadPlatformsFailed' });
});

test('stores show the localized message and never the server text', async t => {
  const env = setup(async () => {
    throw httpError(409, { message: 'Username already exists' });
  });
  t.after(() => env.cleanup());
  env.storage.setItem('accessToken', 'access');
  env.storage.setItem('refreshToken', 'refresh');
  env.useAuthStore.setState({ isAuthenticated: true, tokens: { accessToken: 'access', refreshToken: 'refresh' } });
  await env.i18n.changeLanguage('zh-CN');
  await assert.rejects(() => env.useAuthStore.getState().updateUsername({ username: 'taken' }));
  assert.equal(env.useAuthStore.getState().updateUsernameError, '该用户名已被使用，请换一个。');
});

test('updating a binding tells the two 404s apart by the server message', t => {
  const { describe } = load(t);
  assert.deepEqual(describe('updateBinding', httpError(404, { message: 'User platform not found' })), { key: 'errors.bindingNotFound' });
  assert.deepEqual(describe('updateBinding', httpError(404, { message: 'Platform not found' })), { key: 'errors.platformNotFound' });
  assert.deepEqual(describe('updateBinding', httpError(404)), { key: 'errors.bindingNotFound' });
  assert.deepEqual(describe('updateBinding', httpError(409, { message: 'conflict' })), { key: 'errors.bindingExists' });
  assert.deepEqual(describe('updateBinding', httpError(500)), { key: 'errors.updateUserPlatformFailed' });
});

test('a 403 on the secondary-password routes names the check field that was sent', t => {
  const { describe } = load(t);
  const forbidden = httpError(403, { message: 'Invalid password' });
  assert.deepEqual(describe('setSecondaryPasswordWithPassword', forbidden), { key: 'errors.signInPasswordIncorrect' });
  assert.deepEqual(describe('setSecondaryPasswordWithSecondaryPassword', forbidden), { key: 'errors.secondaryPasswordIncorrect' });
  assert.deepEqual(describe('clearSecondaryPassword', forbidden), { key: 'errors.signInPasswordIncorrect' });
  assert.deepEqual(describe('verifySecondaryPassword', forbidden), { key: 'errors.secondaryPasswordIncorrect' });
});

test('a 400 of a change checked with the secondary password does not mention the sign-in password in any locale', async t => {
  const { env, text } = load(t);
  const invalid = httpError(400, { message: 'Secondary password not set' });
  const expected = {
    en: 'The new secondary password was rejected. Check that it has at least 6 characters and matches the confirmation, and that a secondary password is still set.',
    'zh-CN': '新的二级密码未被接受，请确认至少 6 个字符、两次输入一致，且二级密码仍处于已设置状态。',
    'zh-TW': '新的二級密碼未被接受，請確認至少 6 個字元、兩次輸入一致，且二級密碼仍為已設定狀態。',
  };
  const signIn = { en: /sign-in/i, 'zh-CN': /登录密码/, 'zh-TW': /登入密碼/ };
  for (const [language, message] of Object.entries(expected)) {
    await env.i18n.changeLanguage(language);
    assert.equal(text('setSecondaryPasswordWithSecondaryPassword', invalid), message, language);
    assert.doesNotMatch(text('setSecondaryPasswordWithSecondaryPassword', invalid), signIn[language], language);
    assert.match(text('setSecondaryPasswordWithPassword', invalid), signIn[language], language);
  }
});

test('a 400 when saving a secondary password means the new value was rejected', t => {
  const { describe } = load(t);
  const invalid = httpError(400, { message: 'Secondary password must differ from the sign-in password' });
  assert.deepEqual(describe('setSecondaryPasswordWithPassword', invalid), { key: 'errors.secondaryPasswordRejected' });
  assert.deepEqual(describe('setSecondaryPasswordWithSecondaryPassword', invalid), { key: 'errors.secondaryPasswordRejectedWithSecondary' });
  assert.deepEqual(describe('clearSecondaryPassword', invalid), { key: 'errors.clearSecondaryPasswordFailed' });
  assert.deepEqual(describe('verifySecondaryPassword', invalid), { key: 'errors.verifySecondaryPasswordFailed' });
});

test('a 409 at verification means no secondary password is set, and only there', t => {
  const { describe } = load(t);
  const conflict = httpError(409, { message: 'Secondary password not set' });
  assert.deepEqual(describe('verifySecondaryPassword', conflict), { key: 'errors.secondaryPasswordNotSet' });
  assert.deepEqual(describe('setSecondaryPasswordWithPassword', conflict), { key: 'errors.setSecondaryPasswordFailed' });
  assert.deepEqual(describe('clearSecondaryPassword', conflict), { key: 'errors.clearSecondaryPasswordFailed' });
});

test('a throttled secondary-password check shows the wait from Retry-After, otherwise a generic wait', async t => {
  const { env, text } = load(t);
  const operations = ['setSecondaryPasswordWithPassword', 'setSecondaryPasswordWithSecondaryPassword', 'clearSecondaryPassword', 'verifySecondaryPassword'];
  for (const operation of operations) {
    assert.equal(text(operation, httpError(429, { message: 'Too many attempts' }, { 'retry-after': '30' })),
      'Too many attempts. Please try again in 30 seconds.', operation);
    assert.equal(text(operation, httpError(429, { message: 'Too many attempts' }, { 'Retry-After': '900' })),
      'Too many attempts. Please try again in 15 minutes.', operation);
    for (const headers of [{}, { 'retry-after': 'soon' }, { 'retry-after': '1.5' }]) {
      assert.equal(text(operation, httpError(429, { message: 'Too many attempts' }, headers)),
        'Too many attempts. Please try again later.', `${operation} ${JSON.stringify(headers)}`);
    }
  }
  await env.i18n.changeLanguage('zh-CN');
  assert.equal(text('verifySecondaryPassword', httpError(429, {}, { 'retry-after': '30' })), '尝试次数过多，请在30秒钟后重试。');
  await env.i18n.changeLanguage('zh-TW');
  assert.equal(text('verifySecondaryPassword', httpError(403)), '二級密碼不正確。');
});

test('the status and Retry-After helpers read the response of a failed request', t => {
  const { env } = load(t);
  const { errorStatus, retryAfterSeconds } = env.loadModule('services/api/errors.ts');
  const { ServerUnavailableError } = env.loadModule('services/api/client.ts');
  assert.equal(errorStatus(httpError(403)), 403);
  assert.equal(errorStatus(new ServerUnavailableError(httpError(503))), 503);
  assert.equal(errorStatus(networkError()), undefined);
  assert.equal(errorStatus(new Error('offline')), undefined);
  assert.equal(retryAfterSeconds(httpError(429, {}, { 'retry-after': '45' })), 45);
  assert.equal(retryAfterSeconds(httpError(429, {}, { 'retry-after': 'soon' })), null);
  assert.equal(retryAfterSeconds(httpError(503, {}, { 'retry-after': '45' })), null);
  assert.equal(retryAfterSeconds(networkError()), null);
});
