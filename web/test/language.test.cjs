const { test } = require('node:test');
const assert = require('node:assert/strict');
const { setup, response } = require('./auth-harness.cjs');

/** 在测试 harness 中加载语言检测模块。 */
function load(t, adapter) {
  const env = setup(adapter);
  t.after(() => env.cleanup());
  return { env, ...env.loadModule('i18n/language.ts') };
}

test('One interface language throughout: a zh-Hant-TW, en browser is detected as Traditional Chinese', t => {
  const { detectLanguage } = load(t);
  assert.equal(detectLanguage(null, ['zh-Hant-TW', 'en']), 'zh-TW');
});

test('language detection maps each browser tag and takes the first supported match', t => {
  const { detectLanguage } = load(t);
  const cases = [
    [['zh-Hant'], 'zh-TW'],
    [['ZH-hant-hk'], 'zh-TW'],
    [['zh-TW'], 'zh-TW'],
    [['zh-HK'], 'zh-TW'],
    [['zh-MO'], 'zh-TW'],
    [['zh-CN'], 'zh-CN'],
    [['zh-Hans-HK'], 'zh-CN'],
    [['zh'], 'zh-CN'],
    [['en-US'], 'en'],
    [['en'], 'en'],
    [['fr-FR', 'de'], 'en'],
    [['fr-FR', 'zh-HK', 'en'], 'zh-TW'],
    [['ja', 'en-GB', 'zh-CN'], 'en'],
    [[], 'en'],
    [[''], 'en'],
  ];
  for (const [languages, expected] of cases) {
    assert.equal(detectLanguage(null, languages), expected, languages.join(','));
  }
});

test('a saved supported choice wins over the browser languages, and an unsupported one is ignored', t => {
  const { detectLanguage } = load(t);
  assert.equal(detectLanguage('zh-CN', ['zh-Hant-TW', 'en']), 'zh-CN');
  assert.equal(detectLanguage('en', ['zh-TW']), 'en');
  assert.equal(detectLanguage('fr', ['zh-TW']), 'zh-TW');
  assert.equal(detectLanguage('', ['zh']), 'zh-CN');
});

test('One interface language throughout: switching to Simplified Chinese updates the page lang and the next request header', async t => {
  const seen = [];
  const { env, bindDocumentLanguage } = load(t, async config => {
    seen.push(config.headers['Accept-Language']);
    return response(config, { ok: true });
  });
  bindDocumentLanguage(env.i18n);
  assert.equal(env.document.documentElement.lang, 'en');
  await env.api.get('/users/profile');
  await env.i18n.changeLanguage('zh-CN');
  assert.equal(env.document.documentElement.lang, 'zh-CN');
  await env.api.get('/users/profile');
  assert.deepEqual(seen, ['en', 'zh-CN']);
  assert.equal(env.storage.getItem('i18nextLng'), null);
});
