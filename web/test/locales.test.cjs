const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const i18next = require('i18next');

/** 前端源码根目录。 */
const SRC = path.resolve(__dirname, '../src');

/** 语言包所在目录。 */
const LOCALES = path.join(SRC, 'i18n/locales');

/** 需要保持一致的语言包。 */
const LANGUAGES = ['en', 'zh-CN', 'zh-TW'];

/** 由代码动态拼接、无法以字面量出现在源码中的 key 前缀。 */
const DYNAMIC_PREFIXES = [];

/** i18next 复数形式后缀。 */
const PLURAL_SUFFIX = /_(zero|one|two|few|many|other)$/;

/** 中日韩文字与全角标点。 */
const CJK = /[\u3000-\u303f\u3400-\u9fff\uf900-\ufaff\uff00-\uffef]/;

/** 读取指定语言的语言包。 */
function readLocale(language) {
  return JSON.parse(fs.readFileSync(path.join(LOCALES, `${language}.json`), 'utf8'));
}

/** 把嵌套语言包展开为 key 到取值的映射。 */
function flatten(node, prefix = '', out = new Map()) {
  for (const [name, value] of Object.entries(node)) {
    const key = prefix ? `${prefix}.${name}` : name;
    if (value && typeof value === 'object') flatten(value, key, out);
    else out.set(key, value);
  }
  return out;
}

/** 去掉复数后缀后的 key 集合。 */
function baseKeys(entries) {
  return new Set([...entries.keys()].map(key => key.replace(PLURAL_SUFFIX, '')));
}

/** 递归列出目录下除语言包目录外的 .ts/.tsx 源文件。 */
function sourceFiles(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap(entry => {
    const file = path.join(dir, entry.name);
    if (entry.isDirectory()) return file === LOCALES ? [] : sourceFiles(file);
    return /\.tsx?$/.test(entry.name) ? [file] : [];
  });
}

/** 各语言展开后的语言包。 */
const locales = Object.fromEntries(LANGUAGES.map(language => [language, flatten(readLocale(language))]));

test('the three locales have the same keys, apart from plural suffixes', () => {
  const [reference, ...others] = LANGUAGES;
  const expected = baseKeys(locales[reference]);
  for (const language of others) {
    const actual = baseKeys(locales[language]);
    const missing = [...expected].filter(key => !actual.has(key));
    const extra = [...actual].filter(key => !expected.has(key));
    assert.deepEqual({ missing, extra }, { missing: [], extra: [] }, `${language} differs from ${reference}`);
  }
});

test('every locale key is referenced in web/src', () => {
  const source = sourceFiles(SRC).map(file => fs.readFileSync(file, 'utf8')).join('\n');
  const keys = new Set(LANGUAGES.flatMap(language => [...baseKeys(locales[language])]));
  const unused = [...keys].filter(key =>
    !['"', "'", '`'].some(quote => source.includes(`${quote}${key}${quote}`))
    && !DYNAMIC_PREFIXES.some(prefix => key.startsWith(prefix)));
  assert.deepEqual(unused, [], 'unreferenced locale keys');
});

test('locale values are not empty and English values contain no CJK text', () => {
  for (const language of LANGUAGES) {
    const empty = [...locales[language]].filter(([, value]) => typeof value !== 'string' || !value.trim()).map(([key]) => key);
    assert.deepEqual(empty, [], `${language} has empty values`);
  }
  const cjk = [...locales.en].filter(([, value]) => CJK.test(value)).map(([key]) => key);
  assert.deepEqual(cjk, [], 'en has CJK text');
});

test('plural keys resolve in every language', async () => {
  const instance = i18next.createInstance();
  await instance.init({
    resources: Object.fromEntries(LANGUAGES.map(language => [language, { translation: readLocale(language) }])),
    lng: 'en',
    fallbackLng: false,
  });
  assert.equal(instance.t('dashboard.accountCount', { count: 1 }), '1 account');
  assert.equal(instance.t('dashboard.accountCount', { count: 2 }), '2 accounts');
  assert.equal(instance.t('dashboard.accountCount', { count: 2, lng: 'zh-CN' }), '共 2 个账户');
  assert.equal(instance.t('dashboard.accountCount', { count: 2, lng: 'zh-TW' }), '共 2 個帳戶');
});

test('masked copy and verification texts match the design in every language', () => {
  const expected = {
    'dashboard.codeUnavailable': {
      en: "Couldn't get the code. Try again.",
      'zh-CN': '未能获取验证码，请重试。',
      'zh-TW': '無法取得驗證碼，請重試。',
    },
    'dashboard.copyFailedMasked': {
      en: 'Copy failed. Show the card to copy the code by hand.',
      'zh-CN': '复制失败，请显示卡片后手动复制验证码。',
      'zh-TW': '複製失敗，請顯示卡片後手動複製驗證碼。',
    },
    'dashboard.editClosedMasked': {
      en: 'The card was hidden, so editing closed without saving.',
      'zh-CN': '卡片已隐藏，编辑已关闭，修改未保存。',
      'zh-TW': '卡片已隱藏，編輯已關閉，修改未儲存。',
    },
    'privacy.verifyHint': {
      en: 'For the next 5 minutes, you can show or copy any card without verifying again.',
      'zh-CN': '接下来 5 分钟内显示或复制其他卡片无需再次验证。',
      'zh-TW': '接下來 5 分鐘內顯示或複製其他卡片無需再次驗證。',
    },
    'privacy.requiredBody': {
      en: 'Verify a secondary password to show or copy codes and to show account names. You can set one in User Settings.',
      'zh-CN': '验证二级密码后才能查看或复制验证码，以及查看账户名称。你可以在用户设置中设置二级密码。',
      'zh-TW': '驗證二級密碼後才能查看或複製驗證碼，以及查看帳戶名稱。你可以在使用者設定中設定二級密碼。',
    },
  };
  for (const [key, values] of Object.entries(expected)) {
    for (const language of LANGUAGES) assert.equal(locales[language].get(key), values[language], `${language} ${key}`);
  }
});

test('card control labels take a name parameter instead of the account', () => {
  const keys = ['privacy.showCardFor', 'privacy.hideCardFor', 'dashboard.accountActions', 'dashboard.copyAccount'];
  for (const language of LANGUAGES) {
    for (const key of keys) {
      const value = locales[language].get(key);
      assert.ok(value.includes('{{name}}'), `${language} ${key} lacks {{name}}`);
      assert.ok(!value.includes('{{account}}'), `${language} ${key} still uses {{account}}`);
    }
  }
});
