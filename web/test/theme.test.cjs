const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const ts = require('typescript');

const root = path.resolve(__dirname, '..');
const KEY = 'webtotp-theme';

/** 构造带 classList、style 的假 document 与可切换的假 matchMedia。 */
function createEnv({ stored = null, systemDark = false, storageThrows = false } = {}) {
  const values = new Map(stored === null ? [] : [[KEY, stored]]);
  const classes = new Set();
  const mediaListeners = new Set();
  const windowListeners = new Set();
  const state = { systemDark, storageThrows };
  const localStorage = {
    getItem(key) {
      if (state.storageThrows) throw new Error('denied');
      return values.has(key) ? values.get(key) : null;
    },
    setItem(key, value) {
      if (state.storageThrows) throw new Error('denied');
      values.set(key, String(value));
    },
    removeItem(key) {
      if (state.storageThrows) throw new Error('denied');
      values.delete(key);
    },
  };
  const media = {
    get matches() { return state.systemDark; },
    addEventListener: (_, fn) => mediaListeners.add(fn),
    removeEventListener: (_, fn) => mediaListeners.delete(fn),
  };
  const document = {
    documentElement: {
      classList: { toggle: (name, on) => { if (on) classes.add(name); else classes.delete(name); } },
      style: { colorScheme: '' },
    },
  };
  const window = {
    matchMedia: () => media,
    addEventListener: (_, fn) => windowListeners.add(fn),
    removeEventListener: (_, fn) => windowListeners.delete(fn),
  };
  return {
    values, classes, mediaListeners, windowListeners, state, localStorage, media, document, window,
    isDark: () => classes.has('dark'),
    scheme: () => document.documentElement.style.colorScheme,
    setSystemDark(value) {
      state.systemDark = value;
      mediaListeners.forEach(fn => fn({ matches: value }));
    },
    fireStorage(key) {
      windowListeners.forEach(fn => fn({ key }));
    },
  };
}

/** 用 TypeScript 转译并在假浏览器环境中加载 theme.ts。 */
function loadTheme(env) {
  const source = fs.readFileSync(path.join(root, 'src/theme.ts'), 'utf8');
  const { outputText } = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 },
  });
  const exports = {};
  vm.runInNewContext(outputText, {
    exports, window: env.window, document: env.document, localStorage: env.localStorage,
  });
  return exports;
}

/** 在假浏览器环境中执行 theme-init.js。 */
function runInit(env) {
  const source = fs.readFileSync(path.join(root, 'public/theme-init.js'), 'utf8');
  vm.runInNewContext(source, { window: env.window, document: env.document, localStorage: env.localStorage });
}

test('parseThemeMode accepts light and dark and reads everything else as system', () => {
  const { parseThemeMode } = loadTheme(createEnv());
  assert.equal(parseThemeMode('light'), 'light');
  assert.equal(parseThemeMode('dark'), 'dark');
  for (const value of [null, undefined, 'system', 'blue', '', 'DARK', 1]) {
    assert.equal(parseThemeMode(value), 'system');
  }
});

test('resolveTheme combines every mode with a light and a dark system', () => {
  const { resolveTheme } = loadTheme(createEnv());
  assert.equal(resolveTheme('system', false), 'light');
  assert.equal(resolveTheme('system', true), 'dark');
  assert.equal(resolveTheme('light', false), 'light');
  assert.equal(resolveTheme('light', true), 'light');
  assert.equal(resolveTheme('dark', false), 'dark');
  assert.equal(resolveTheme('dark', true), 'dark');
});

test('THEME_STORAGE_KEY is webtotp-theme', () => {
  assert.equal(loadTheme(createEnv()).THEME_STORAGE_KEY, KEY);
});

test('getThemeMode reads the saved mode and treats unknown values as system', () => {
  const env = createEnv({ stored: 'dark' });
  const theme = loadTheme(env);
  assert.equal(theme.getThemeMode(), 'dark');
  env.values.set(KEY, 'blue');
  assert.equal(theme.getThemeMode(), 'system');
  env.values.delete(KEY);
  assert.equal(theme.getThemeMode(), 'system');
});

test('setThemeMode stores light and dark, removes the key for system, and applies immediately', () => {
  const env = createEnv({ systemDark: false });
  const theme = loadTheme(env);
  theme.setThemeMode('dark');
  assert.equal(env.values.get(KEY), 'dark');
  assert.equal(env.isDark(), true);
  assert.equal(env.scheme(), 'dark');
  theme.setThemeMode('light');
  assert.equal(env.values.get(KEY), 'light');
  assert.equal(env.isDark(), false);
  assert.equal(env.scheme(), 'light');
  theme.setThemeMode('system');
  assert.equal(env.values.has(KEY), false);
  assert.equal(env.isDark(), false);
});

test('setThemeMode system follows a dark system', () => {
  const env = createEnv({ stored: 'light', systemDark: true });
  const theme = loadTheme(env);
  theme.setThemeMode('system');
  assert.equal(env.values.has(KEY), false);
  assert.equal(env.isDark(), true);
});

test('setThemeMode notifies subscribers until they unsubscribe', () => {
  const env = createEnv();
  const theme = loadTheme(env);
  let calls = 0;
  const unsubscribe = theme.subscribeThemeMode(() => { calls += 1; });
  theme.setThemeMode('dark');
  assert.equal(calls, 1);
  unsubscribe();
  theme.setThemeMode('light');
  assert.equal(calls, 1);
});

test('a system change re-applies in system mode but not in light or dark mode', () => {
  const env = createEnv({ systemDark: false });
  const theme = loadTheme(env);
  const stop = theme.startThemeSync();
  assert.equal(env.isDark(), false);
  env.setSystemDark(true);
  assert.equal(env.isDark(), true);
  theme.setThemeMode('light');
  assert.equal(env.isDark(), false);
  env.setSystemDark(false);
  env.setSystemDark(true);
  assert.equal(env.isDark(), false);
  theme.setThemeMode('dark');
  env.setSystemDark(false);
  assert.equal(env.isDark(), true);
  stop();
});

test('startThemeSync applies the saved mode over the system setting', () => {
  const env = createEnv({ stored: 'dark', systemDark: false });
  loadTheme(env).startThemeSync();
  assert.equal(env.isDark(), true);
  assert.equal(env.scheme(), 'dark');
});

test('a storage event for the theme key or a clear re-applies and notifies, other keys are ignored', () => {
  const env = createEnv({ systemDark: false });
  const theme = loadTheme(env);
  let calls = 0;
  theme.subscribeThemeMode(() => { calls += 1; });
  theme.startThemeSync();
  env.values.set(KEY, 'dark');
  env.fireStorage('other-key');
  assert.equal(env.isDark(), false);
  assert.equal(calls, 0);
  env.fireStorage(KEY);
  assert.equal(env.isDark(), true);
  assert.equal(calls, 1);
  env.values.delete(KEY);
  env.fireStorage(null);
  assert.equal(env.isDark(), false);
  assert.equal(calls, 2);
});

test('the stop function removes every listener', () => {
  const env = createEnv();
  const stop = loadTheme(env).startThemeSync();
  assert.equal(env.mediaListeners.size, 1);
  assert.equal(env.windowListeners.size, 1);
  stop();
  assert.equal(env.mediaListeners.size, 0);
  assert.equal(env.windowListeners.size, 0);
});

test('setThemeMode does not throw when localStorage throws and the mode still applies to the current page', () => {
  const env = createEnv({ storageThrows: true, systemDark: false });
  const theme = loadTheme(env);
  let calls = 0;
  theme.subscribeThemeMode(() => { calls += 1; });
  assert.doesNotThrow(() => theme.setThemeMode('dark'));
  assert.equal(theme.getThemeMode(), 'dark');
  assert.equal(env.isDark(), true);
  assert.equal(calls, 1);
  theme.setThemeMode('system');
  assert.equal(theme.getThemeMode(), 'system');
  assert.equal(env.isDark(), false);
});

test('theme-init.js uses the same storage key and values as theme.ts', () => {
  const { THEME_STORAGE_KEY } = loadTheme(createEnv());
  const init = fs.readFileSync(path.join(root, 'public/theme-init.js'), 'utf8');
  assert.ok(init.includes(`'${THEME_STORAGE_KEY}'`));
  assert.ok(init.includes("'light'"));
  assert.ok(init.includes("'dark'"));
});

test('theme-init.js applies the saved mode, otherwise the system setting', () => {
  const cases = [
    [{ stored: 'dark', systemDark: false }, true],
    [{ stored: 'light', systemDark: true }, false],
    [{ stored: 'blue', systemDark: true }, true],
    [{ stored: 'system', systemDark: false }, false],
    [{ stored: null, systemDark: true }, true],
    [{ stored: null, systemDark: false }, false],
    [{ storageThrows: true, systemDark: true }, true],
    [{ storageThrows: true, systemDark: false }, false],
  ];
  for (const [options, expected] of cases) {
    const env = createEnv(options);
    runInit(env);
    assert.equal(env.isDark(), expected, JSON.stringify(options));
    assert.equal(env.scheme(), expected ? 'dark' : 'light', JSON.stringify(options));
  }
});
