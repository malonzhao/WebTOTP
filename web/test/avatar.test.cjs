const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { setup } = require('./auth-harness.cjs');

function load(t) {
  const env = setup(async () => ({}));
  t.after(() => env.cleanup());
  return env.loadModule('utils/avatar.ts');
}

test('the initial is the upper-cased first grapheme of the trimmed name', t => {
  const { avatarInitial } = load(t);
  assert.equal(avatarInitial('github'), 'G');
  assert.equal(avatarInitial('微信'), '微');
  assert.equal(avatarInitial('🇯🇵 Japan Post'), '🇯🇵');
  assert.equal(avatarInitial('  slack '), 'S');
});

test('a missing, empty, or blank name gives "?" and the neutral color', t => {
  const { avatarInitial, avatarColor, AVATAR_NEUTRAL } = load(t);
  for (const name of [undefined, '', '   ']) {
    assert.equal(avatarInitial(name), '?');
    assert.equal(avatarColor(name), AVATAR_NEUTRAL);
  }
});

test('the color is deterministic and comes from the palette', t => {
  const { avatarColor, AVATAR_PALETTE } = load(t);
  for (const name of ['github', '微信', '🇯🇵 Japan Post', 'slack']) {
    const color = avatarColor(name);
    assert.equal(avatarColor(name), color);
    assert.equal(avatarColor(`  ${name} `), color);
    assert.ok(AVATAR_PALETTE.includes(color));
  }
});

test('every palette entry appears as a literal in the source', t => {
  const { AVATAR_PALETTE } = load(t);
  const source = fs.readFileSync(path.resolve(__dirname, '../src/utils/avatar.ts'), 'utf8');
  assert.equal(AVATAR_PALETTE.length, 8);
  for (const entry of AVATAR_PALETTE) assert.ok(source.includes(`"${entry}"`), entry);
});
