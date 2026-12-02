"use strict";

const common = require("./common.cjs");

common.applyEnv(common.buildEnv(common.LEGACY_DB_PATH));

const bcrypt = require(require.resolve("bcrypt", { paths: [common.API_DIR] }));
const jwt = common.requireJsonwebtoken();
const base32 = common.requireBase32();

/** 用于生成固定长度 ASCII 密码的字符表。 */
const ASCII_PATTERN =
  "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ-_";

/** 恰好 72 字节的 ASCII 密码。 */
const P72 = (ASCII_PATTERN + ASCII_PATTERN).slice(0, 72);

/** 前 71 字节与 P72 相同的 ASCII 前缀。 */
const P71 = P72.slice(0, 71);

/** 加密样本明文。 */
const CIPHERTEXT_PLAINTEXTS = [
  "JBSWY3DPEHPK3PXP",
  "jbswy3dpehpk3pxp",
  "JBSW Y3DP EHPK 3PXP",
  "JBSWY3DPEHPK3PXPJBSWY3DPEH======",
  "",
  "A",
  "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ",
  "JBSWY3DPEHPK3PXP".repeat(14),
  "密钥-ключ-🔑",
  "colon:separated:value",
  'quote"backslash\\newline\ntab\t',
];

/** TOTP 采样时刻（毫秒）。 */
const TOTP_TIMES = [
  59000, 1111111109000, 1234567890000, 1700000000000, 1700000009999,
  1700000010000, 2000000000000, 20000000000000,
];

/** 生成解码后为指定字节数的 base32 secret。 */
function secretOfBytes(n) {
  const bytes = Buffer.from(
    Array.from({ length: n }, (_, i) => (i * 37 + 11) & 0xff),
  );
  const secret = base32.encode(bytes);
  if (base32.decode(secret).length !== n)
    throw new Error(`bytes-${n} 解码长度不符`);
  return secret;
}

/** 构造 TOTP 样本 secret 列表。 */
function totpSecrets() {
  const list = [
    ["reference-upper", "JBSWY3DPEHPK3PXP"],
    ["reference-lower", "jbswy3dpehpk3pxp"],
    ["mixed-case", "JbSwY3DpEhPk3PxP"],
    ["unpadded-26", "JBSWY3DPEHPK3PXPJBSWY3DPEH"],
    ["padded-26", "JBSWY3DPEHPK3PXPJBSWY3DPEH======"],
    ["padding-in-middle", "JBSWY3DP==EHPK3PXP"],
    ["digit-one", "JBSWY3DPEHPK3PX1"],
    ["letter-i", "JBSWY3DPEHPK3PXI"],
    ["digit-zero", "JBSWY3DPEHPK3PX0"],
    ["letter-o", "JBSWY3DPEHPK3PXO"],
    ["spaced", "JBSW Y3DP EHPK 3PXP"],
    ["spaced-lower", "jbsw y3dp ehpk 3pxp"],
    ["trailing-newline", "JBSWY3DPEHPK3PXP\n"],
    ["illegal-8", "JBSWY3DPEHPK3PX8"],
    ["illegal-9", "JBSWY3DPEHPK3PX9"],
    ["illegal-dash", "JBSW-Y3DP-EHPK-3PXP"],
    ["illegal-bang", "JBSWY3DPEHPK3PX!"],
    ["illegal-underscore", "JBSWY3DP_EHPK3PXP"],
    ["empty", ""],
    ["rfc6238-sha1-seed", "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"],
  ];
  for (let n = 1; n <= 9; n++)
    list.push([`prefix-${n}-ABCDEFGHI`, "ABCDEFGHI".slice(0, n)]);
  for (let n = 1; n <= 9; n++)
    list.push([`prefix-${n}-JBSWY3DPE`, "JBSWY3DPE".slice(0, n)]);
  for (const n of [10, 16, 20, 32, 64])
    list.push([`bytes-${n}`, secretOfBytes(n)]);
  return list;
}

/** 生成加密样本并用 decryptSecret 自检。 */
function buildCiphertexts() {
  const { UserPlatformsRepository } = common.requireDist(
    "user-platforms/user-platforms.repository",
  );
  const repo = new UserPlatformsRepository(null);
  return CIPHERTEXT_PLAINTEXTS.map((plaintext) => {
    const ciphertext = repo.encryptSecret(plaintext);
    if (repo.decryptSecret(ciphertext) !== plaintext)
      throw new Error(`解密自检失败: ${plaintext}`);
    return { plaintext, ciphertext };
  });
}

/** 生成 TOTP 样本，抛异常的记录 error。 */
function buildTotp() {
  const out = [];
  for (const [label, secret] of totpSecrets()) {
    for (const timeMs of TOTP_TIMES) {
      try {
        out.push({
          label,
          secret,
          timeMs,
          code: common.totpCode(secret, timeMs),
        });
      } catch (err) {
        out.push({ label, secret, timeMs, error: err.message });
      }
    }
  }
  return out;
}

/** 生成 bcrypt 哈希样本与 compare 真值表。 */
async function buildBcrypt() {
  const passwords = [
    ["admin123", "admin123"],
    ["short-6", "short1"],
    ["empty", ""],
    ["only-letters", "onlyletters"],
    ["multibyte", "pässwörd-密码-🔑"],
    ["ascii-72-bytes", P72],
    ["ascii-73-bytes", `${P72}X`],
    ["ascii-100-bytes", `${P72}${"Z".repeat(28)}`],
    ["multibyte-crossing-72", `${P71}é`],
  ];
  const hashes = [];
  for (const [label, password] of passwords) {
    hashes.push({ label, password, hash: await bcrypt.hash(password, 10) });
  }
  const byLabel = Object.fromEntries(hashes.map((h) => [h.label, h]));
  const pairs = [];
  for (const h of hashes) {
    pairs.push([`${h.label}/correct`, h.password, h.hash]);
    pairs.push([`${h.label}/wrong`, `wrong-${h.password}`, h.hash]);
  }
  pairs.push([
    "ascii-72-bytes/suffix-after-72",
    `${P72}-wrong`,
    byLabel["ascii-72-bytes"].hash,
  ]);
  pairs.push([
    "ascii-73-bytes/first-72-bytes",
    P72,
    byLabel["ascii-73-bytes"].hash,
  ]);
  pairs.push([
    "ascii-100-bytes/first-72-bytes",
    P72,
    byLabel["ascii-100-bytes"].hash,
  ]);
  pairs.push([
    "ascii-100-bytes/first-73-bytes",
    `${P72}Z`,
    byLabel["ascii-100-bytes"].hash,
  ]);
  pairs.push([
    "ascii-72-bytes/73-byte-password",
    `${P72}X`,
    byLabel["ascii-72-bytes"].hash,
  ]);
  pairs.push([
    "ascii-72-bytes/71-byte-prefix",
    P71,
    byLabel["ascii-72-bytes"].hash,
  ]);
  pairs.push(["empty/empty", "", byLabel.empty.hash]);
  pairs.push(["empty/non-empty", "x", byLabel.empty.hash]);
  pairs.push([
    "multibyte-crossing-72/same-first-byte",
    `${P71}è`,
    byLabel["multibyte-crossing-72"].hash,
  ]);
  pairs.push([
    "multibyte-crossing-72/71-byte-prefix",
    P71,
    byLabel["multibyte-crossing-72"].hash,
  ]);
  pairs.push([
    "admin123/2a-prefix",
    "admin123",
    byLabel.admin123.hash.replace(/^\$2b\$/, "$2a$"),
  ]);
  pairs.push([
    "admin123/2y-prefix",
    "admin123",
    byLabel.admin123.hash.replace(/^\$2b\$/, "$2y$"),
  ]);
  pairs.push(["admin123/case-differs", "Admin123", byLabel.admin123.hash]);
  const compares = [];
  for (const [label, password, hash] of pairs) {
    compares.push({
      label,
      password,
      hash,
      matches: await bcrypt.compare(password, hash),
    });
  }
  return { hashes, compares };
}

/** 用 jsonwebtoken 以固定 iat 记录 expiresIn 输入对应的秒数。 */
function buildDurations() {
  const inputs = [
    "1800s",
    "30m",
    "2h",
    "7d",
    "1w",
    "1y",
    "500ms",
    "1500ms",
    "1800",
    "0",
    "1.5h",
    "30 minutes",
    "2 days",
    "1H",
    "10 S",
    "-1h",
    "abc",
    "10x",
    "1 0s",
    "s",
    " 30m",
    "30m ",
    ".5h",
    "1.5",
    "1000",
    "1 week",
    "2hrs",
    "10sec",
    "1m30s",
    "36500d",
  ];
  const iat = 1700000000;
  return inputs.map((input) => {
    try {
      const token = jwt.sign(
        { sub: "duration", iat },
        common.TEST_CONFIG.jwtSecret,
        { expiresIn: input },
      );
      return { input, seconds: jwt.decode(token).exp - iat };
    } catch (err) {
      return { input, error: err.message };
    }
  });
}

/** 生成 golden.json 中不依赖 legacy.db 的部分。 */
async function main() {
  const { hashes, compares } = await buildBcrypt();
  const golden = {
    config: { ...common.TEST_CONFIG },
    ciphertexts: buildCiphertexts(),
    totp: buildTotp(),
    bcrypt: hashes,
    bcryptCompare: compares,
    durations: buildDurations(),
    tokens: [],
    legacyUsers: [],
    legacyBindings: [],
  };
  common.writeJson(common.GOLDEN_PATH, golden);
  console.log(
    `golden.json 已写出：totp ${golden.totp.length} 条，ciphertexts ${golden.ciphertexts.length} 条`,
  );
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
