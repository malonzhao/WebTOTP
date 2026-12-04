const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const ts = require('typescript');

/** 按 auth-harness 的方式转译并执行 secret.ts，返回其导出。 */
function loadSecret() {
  const file = path.resolve(__dirname, '../src/utils/secret.ts');
  const { outputText } = ts.transpileModule(fs.readFileSync(file, 'utf8'), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020, esModuleInterop: true },
  });
  const exports = {};
  vm.runInNewContext(outputText, { exports }, { filename: file });
  return exports;
}

const { checkSecret } = loadSecret();
const { vectors } = JSON.parse(fs.readFileSync(path.resolve(__dirname, '../../testdata/secret-normalization.json'), 'utf8'));

test('secret normalization matches the shared vectors', () => {
  assert.ok(vectors.length > 0);
  for (const vector of vectors) {
    const result = checkSecret(vector.input);
    if ('normalized' in vector) {
      assert.equal(result.error, null, vector.name);
      assert.equal(result.secret, vector.normalized, vector.name);
    } else {
      assert.equal(result.error, vector.error, vector.name);
    }
  }
});

test('secret separators follow Go unicode.IsSpace rather than the JavaScript \\s class', () => {
  const spaces = ['\t', '\n', '\v', '\f', '\r', ' ', '\u0085', '\u00a0', '\u1680', '\u2000', '\u2001', '\u2002', '\u2003', '\u2004', '\u2005', '\u2006', '\u2007', '\u2008', '\u2009', '\u200a', '\u2028', '\u2029', '\u202f', '\u205f', '\u3000'];
  for (const space of spaces) {
    const result = checkSecret(`JBSWY3DP${space}EHPK3PXP`);
    assert.equal(result.error, null, JSON.stringify(space));
    assert.equal(result.secret, 'JBSWY3DPEHPK3PXP', JSON.stringify(space));
  }
  assert.equal(checkSecret('JBSWY3DP\ufeffEHPK3PXP').error, 'alphabet');
});
