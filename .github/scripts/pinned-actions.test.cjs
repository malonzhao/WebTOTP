const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

/** 固定到完整提交 SHA 的第三方 action 引用。 */
const PINNED = /^[\w.-]+\/[\w.-]+(\/[^@\s]+)?@[0-9a-f]{40}$/;

/** 提取工作流文本中的全部 uses 引用及其行号与行尾注释，无法解析的 uses 行原样返回以判为违规。 */
const usesOf = text => text.split('\n').flatMap((s, i) => {
  const m = /^\s*(?:-\s+)?uses:\s*(['"]?)([^'"\s#]+)\1\s*(?:#\s*(.*?))?\s*$/.exec(s);
  if (m) return [{line: i + 1, ref: m[2], comment: m[3] ?? ''}];
  return /(^|[\s{,])uses\s*:/.test(s) ? [{line: i + 1, ref: s.trim(), comment: ''}] : [];
});

/** 判断引用是否为本地引用或已固定 SHA 且带 vX.Y.Z 版本注释。 */
const pinned = u => u.ref.startsWith('./') || (PINNED.test(u.ref) && /^v\d+\.\d+\.\d+(\s|$)/.test(u.comment));

test('pinning rule classifies fixture references',()=>{
  const sha = '0123456789abcdef0123456789abcdef01234567';
  const text = [
    'steps:',
    '  - uses: actions/checkout@v4',
    `  - uses: actions/setup-go@${sha.slice(0, 7)} # v5.0.0`,
    `  - uses: actions/setup-node@${sha}`,
    `  - uses: docker://rhysd/actionlint@sha256:${'a'.repeat(64)} # v1.7.12`,
    `  - uses: ACTIONS/cache@${sha.toUpperCase()} # v4.0.0`,
    '    uses: ./.github/workflows/ci.yml',
    `  - uses: "actions/upload-artifact@${sha}" # v4.6.2`,
    `    uses: github/codeql-action/init@${sha} # v3.29.0`,
    '  - uses:',
    '      actions/checkout@v4',
    '  - {uses: actions/checkout@v4}',
  ].join('\n');
  const refs = usesOf(text);
  assert.equal(refs.length, 10);
  assert.deepEqual(refs.filter(u => !pinned(u)).map(u => u.line), [2, 3, 4, 5, 6, 10, 12]);
});

test('workflows pin every third-party action',()=>{
  const dir = path.join(__dirname, '..', 'workflows');
  const files = fs.readdirSync(dir).filter(f => /\.ya?ml$/.test(f)).sort();
  const refs = files.flatMap(f => usesOf(fs.readFileSync(path.join(dir, f), 'utf8')).map(u => ({...u, file: f})));
  assert.ok(refs.length > 0, 'expected at least one uses: reference');
  const bad = refs.filter(u => !pinned(u)).map(u => `${u.file}:${u.line} ${u.ref}`);
  assert.equal(bad.length, 0, `Unpinned actions:\n${bad.join('\n')}`);
});
