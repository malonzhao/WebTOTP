const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const ts = require('typescript');
const axios = require('axios');
const i18next = require('i18next');

const locales = path.resolve(__dirname, '../src/i18n/locales');

/** 用真实语言包创建独立的 i18next 实例，默认语言为 en。 */
function createI18n() {
  const i18n = i18next.createInstance();
  const resources = Object.fromEntries(['en', 'zh-CN', 'zh-TW'].map(lng => [
    lng, { translation: JSON.parse(fs.readFileSync(path.join(locales, `${lng}.json`), 'utf8')) },
  ]));
  i18n.init({ resources, lng: 'en', fallbackLng: 'en', interpolation: { escapeValue: false }, initAsync: false, showSupportNotice: false });
  return i18n;
}

/** 模拟同源多个标签页共享的 localStorage：每次变更异步地向其他已连接窗口派发 storage 事件。 */
function createStorageArea() {
  const values = new Map();
  const windows = new Set();
  const notify = (source, key, oldValue, newValue) => {
    for (const target of windows) {
      if (target === source) continue;
      setImmediate(() => target.dispatchEvent(Object.assign(new Event('storage'), { key, oldValue, newValue })));
    }
  };
  return {
    values,
    connect(window) {
      windows.add(window);
      const storage = {
        getItem: key => values.get(key) ?? null,
        setItem(key, value) {
          const oldValue = values.get(key) ?? null;
          values.set(key, String(value));
          if (oldValue !== String(value)) notify(window, key, oldValue, String(value));
        },
        removeItem(key) {
          if (!values.has(key)) return;
          const oldValue = values.get(key);
          values.delete(key);
          notify(window, key, oldValue, null);
        },
      };
      return { storage, disconnect: () => windows.delete(window) };
    },
  };
}

/** 用真实 Axios 与 Zustand 执行生产 TypeScript，只替换浏览器全局对象、HTTP adapter 与传入的模块；传入 area 时与其他实例共享 localStorage。 */
function setup(adapter, mocks = {}, globals = {}, { area = createStorageArea() } = {}) {
  const i18n = createI18n();
  mocks = { '../i18n': { __esModule: true, default: i18n }, '../../i18n': { __esModule: true, default: i18n }, ...mocks };
  const document = Object.assign(new EventTarget(), { documentElement: { lang: '' }, visibilityState: 'visible' });
  const cache = new Map();
  const window = new EventTarget();
  const { storage, disconnect } = area.connect(window);
  global.localStorage = storage;
  global.window = { localStorage: storage };
  const previousAdapter = axios.defaults.adapter;
  axios.defaults.adapter = adapter;

  function load(file) {
    if (cache.has(file)) return cache.get(file);
    const exports = {};
    cache.set(file, exports);
    const source = fs.readFileSync(file, 'utf8')
      .replace('import.meta.env.VITE_API_BASE_URL', 'undefined');
    const { outputText } = ts.transpileModule(source, {
      compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020, esModuleInterop: true },
    });
    vm.runInNewContext(outputText, {
      exports, window, document, localStorage: storage, CustomEvent, setTimeout, clearTimeout, setInterval, clearInterval, atob, URL, URLSearchParams,
      console: { log() {}, warn() {}, error() {} },
      ...globals,
      require(name) {
        if (mocks[name]) return mocks[name];
        if (name.startsWith('.')) return load(path.resolve(path.dirname(file), name + '.ts'));
        return require(name);
      },
    }, { filename: file });
    return exports;
  }

  const src = path.resolve(__dirname, '../src');
  const auth = load(path.join(src, 'stores/auth.store.ts'));
  const unregister = load(path.join(src, 'stores/auth-events.ts')).registerAuthEvents();
  const client = load(path.join(src, 'services/api/client.ts'));
  Object.assign(client.refreshRaceTiming, { waitMs: 20, pollMs: 5 });
  const api = client.apiClient;
  axios.defaults.adapter = previousAdapter;
  return {
    ...auth, storage, api, i18n, window, document, refreshRaceTiming: client.refreshRaceTiming,
    loadModule: relative => load(path.join(src, relative)),
    loadPlatformsStore: () => load(path.join(src, 'stores/platforms.store.ts')).usePlatformsStore,
    loadStore: () => load(path.join(src, 'stores/user-platforms.store.ts')).useUserPlatformsStore,
    cleanup() { unregister(); disconnect(); delete global.localStorage; delete global.window; },
  };
}

const response = (config, data, status = 200) => ({ config, data, status, statusText: 'test', headers: {} });
function reject(config, status = 401) {
  throw new axios.AxiosError('Request failed', 'ERR_BAD_REQUEST', config, null, response(config, {}, status));
}
function signedIn(env) {
  env.storage.setItem('accessToken', 'old-access');
  env.storage.setItem('refreshToken', 'old-refresh');
  env.useAuthStore.setState({ isAuthenticated: true, tokens: { accessToken: 'old-access', refreshToken: 'old-refresh' } });
}
/** 等待已排队的 storage 事件与其触发的异步工作完成。 */
async function settle() {
  for (let i = 0; i < 5; i++) await new Promise(resolve => setImmediate(resolve));
}
/** 构造一个 payload 只含 sub 的 JWT 形式 access token。 */
function jwtFor(sub, suffix = 'sig') {
  const part = value => Buffer.from(JSON.stringify(value)).toString('base64url');
  return `${part({ alg: 'HS256', typ: 'JWT' })}.${part({ sub })}.${suffix}`;
}
module.exports = { setup, createStorageArea, settle, response, reject, signedIn, jwtFor };
