const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const ts = require('typescript');

/** 转译并执行 src/utils 下的指定模块，./secret 依赖按同样方式加载。 */
function loadModule(name) {
  const file = path.resolve(__dirname, `../src/utils/${name}.ts`);
  const { outputText } = ts.transpileModule(fs.readFileSync(file, 'utf8'), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020, esModuleInterop: true },
  });
  const exports = {};
  const load = (request) => loadModule(path.basename(request));
  vm.runInNewContext(outputText, { exports, require: load, URL, URLSearchParams }, { filename: file });
  return exports;
}

const parse = loadModule('otpauth').parseOtpauth;
/** 调用 parseOtpauth 并把跨上下文结果转为本上下文的普通对象。 */
const parseOtpauth = (raw) => JSON.parse(JSON.stringify(parse(raw)));
const S = 'JBSWY3DPEHPK3PXP';

test('github link decodes the account and issuer', () => {
  assert.deepEqual(
    parseOtpauth(`otpauth://totp/GitHub:alice%40example.com?secret=${S}&issuer=GitHub`),
    { kind: 'ok', secret: S, issuer: 'GitHub', account: 'alice@example.com' },
  );
});

test('issuer comes from the label alone', () => {
  assert.deepEqual(parseOtpauth(`otpauth://totp/Example:bob?secret=${S}`), {
    kind: 'ok', secret: S, issuer: 'Example', account: 'bob',
  });
});

test('link without issuer keeps only the account', () => {
  assert.deepEqual(parseOtpauth(`otpauth://totp/bob?secret=${S}`), { kind: 'ok', secret: S, account: 'bob' });
});

test('issuer parameter wins over the label issuer', () => {
  assert.deepEqual(parseOtpauth(`otpauth://totp/Old:bob?secret=${S}&issuer=New`), {
    kind: 'ok', secret: S, issuer: 'New', account: 'bob',
  });
});

test('mixed-case scheme and type are accepted', () => {
  assert.deepEqual(parseOtpauth(`OTPAUTH://TOTP/Example:bob?secret=${S}`), {
    kind: 'ok', secret: S, issuer: 'Example', account: 'bob',
  });
  assert.deepEqual(parseOtpauth(`OtpAuth://ToTp/bob?secret=${S}`), { kind: 'ok', secret: S, account: 'bob' });
});

test('%3A in the label separates issuer and account', () => {
  assert.deepEqual(parseOtpauth(`otpauth://totp/Example%3Abob?secret=${S}`), {
    kind: 'ok', secret: S, issuer: 'Example', account: 'bob',
  });
});

test('issuer parameter decodes plus and %20 as spaces', () => {
  assert.equal(parseOtpauth(`otpauth://totp/bob?secret=${S}&issuer=My+Bank`).issuer, 'My Bank');
  assert.equal(parseOtpauth(`otpauth://totp/bob?secret=${S}&issuer=My%20Bank`).issuer, 'My Bank');
});

test('link without a label is accepted', () => {
  assert.deepEqual(parseOtpauth(`otpauth://totp?secret=${S}`), { kind: 'ok', secret: S });
  assert.deepEqual(parseOtpauth(`otpauth://totp/?secret=${S}&issuer=Example`), {
    kind: 'ok', secret: S, issuer: 'Example',
  });
});

test('surrounding whitespace is trimmed', () => {
  assert.deepEqual(parseOtpauth(`  \n otpauth://totp/bob?secret=${S}\u3000 \t`), {
    kind: 'ok', secret: S, account: 'bob',
  });
});

test('label parts are trimmed and empty parts are absent', () => {
  assert.deepEqual(parseOtpauth(`otpauth://totp/%20Example%20:%20bob%20?secret=${S}`), {
    kind: 'ok', secret: S, issuer: 'Example', account: 'bob',
  });
  assert.deepEqual(parseOtpauth(`otpauth://totp/:bob?secret=${S}&issuer=`), { kind: 'ok', secret: S, account: 'bob' });
  assert.deepEqual(parseOtpauth(`otpauth://totp/Example:?secret=${S}`), { kind: 'ok', secret: S, issuer: 'Example' });
});

test('explicit default parameters are compatible', () => {
  assert.equal(parseOtpauth(`otpauth://totp/bob?secret=${S}&algorithm=sha1`).kind, 'ok');
  assert.equal(parseOtpauth(`otpauth://totp/bob?secret=${S}&algorithm=SHA1&digits=6&period=30`).kind, 'ok');
});

test('unsupported type or parameters are reported as unsupported', () => {
  const cases = [
    `otpauth://hotp/Example:bob?secret=${S}&counter=0`,
    `otpauth://totp/bob?secret=${S}&digits=8`,
    `otpauth://totp/bob?secret=${S}&algorithm=SHA256`,
    `otpauth://totp/bob?secret=${S}&period=60`,
  ];
  for (const link of cases) assert.deepEqual(parseOtpauth(link), { kind: 'unsupported' }, link);
});

test('missing or empty secret is invalid', () => {
  assert.deepEqual(parseOtpauth('otpauth://totp/bob?issuer=Example'), { kind: 'invalid' });
  assert.deepEqual(parseOtpauth('otpauth://totp/bob?secret='), { kind: 'invalid' });
  assert.deepEqual(parseOtpauth('otpauth://totp/bob'), { kind: 'invalid' });
});

test('malformed escapes and unparsable links are invalid', () => {
  assert.deepEqual(parseOtpauth(`otpauth://totp/%E0%A4%A?secret=${S}`), { kind: 'invalid' });
  assert.deepEqual(parseOtpauth('otpauth://[::1'), { kind: 'invalid' });
});

test('input without the otpauth:// prefix is invalid', () => {
  assert.deepEqual(parseOtpauth(S), { kind: 'invalid' });
  assert.deepEqual(parseOtpauth(`https://totp/bob?secret=${S}`), { kind: 'invalid' });
  assert.deepEqual(parseOtpauth(''), { kind: 'invalid' });
});

test('secret is passed through without normalization', () => {
  assert.equal(parseOtpauth('otpauth://totp/bob?secret=not-base32!1').secret, 'not-base32!1');
  assert.equal(parseOtpauth('otpauth://totp/bob?secret=jbsw%20y3dp').secret, 'jbsw y3dp');
});
