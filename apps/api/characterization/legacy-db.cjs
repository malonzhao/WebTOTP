"use strict";

const fs = require("fs");
const path = require("path");
const common = require("./common.cjs");

common.applyEnv(common.buildEnv(common.LEGACY_DB_PATH));

const bcrypt = require(require.resolve("bcrypt", { paths: [common.API_DIR] }));
const { JwtService } = require(
  require.resolve("@nestjs/jwt", { paths: [common.API_DIR] }),
);
const jwt = common.requireJsonwebtoken();

/** seed 之外需要创建的用户。 */
const EXTRA_USERS = [
  { username: "alice", password: "alice-pass-1" },
  { username: "bob", password: "short1" },
  { username: "carol", password: "carol-pass-1" },
];

/** 通过 HTTP 创建的 8 个平台。 */
const EXTRA_PLATFORMS = [
  "GitLab",
  "AWS",
  "Discord",
  "Bitbucket",
  "Cloudflare",
  "50%_off",
  "snake_case",
  "Slack",
];

/** 以测试密钥通过 HTTP 创建的绑定：[用户, 平台, accountName, secret]。 */
const BINDINGS = [
  ["admin", "GitHub", "octocat", "JBSWY3DPEHPK3PXP"],
  ["admin", "Google", "git-user", "jbswy3dpehpk3pxp"],
  ["admin", "AWS", "GITHUB-UPPER", "JBSW Y3DP EHPK 3PXP"],
  ["admin", "Microsoft", "my%name", "JBSWY3DPEHPK3PXPJBSWY3DPEH======"],
  ["admin", "Facebook", "my_name", "JBSWY3DPEHPK3PX1"],
  ["admin", "Discord", "myXname", "JBSWY3DPEHPK3PX0"],
  ["admin", "Slack", "sales%2026", "JBSWY3DPE"],
  ["admin", "Cloudflare", "plain", ""],
  ["admin", "50%_off", "plain", "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"],
  ["admin", "snake_case", "plain", "JBSWY3DPEHPK3PXPJBSWY3DPEH"],
  ["admin", "Bitbucket", "octocat", "jbsw y3dp ehpk 3pxp"],
  ["admin", "GitLab", "Gitlab-Admin", "JBSWY3DPEHPK3PXI"],
  ["alice", "GitHub", "octocat", "GEZDGNBVGY3TQOJQ"],
  ["alice", "Bitbucket", "alice-bb", "JBSWY3DPEHPK3PXP"],
  ["alice", "Slack", "alice", "MFRGGZDFMZTWQ2LK"],
  ["carol", "GitHub", "carol", "JBSWY3DPEHPK3PXP"],
];

/** 以另一把密钥创建的 bob 绑定。 */
const BOB_BINDING = ["bob", "Google", "bob", "JBSWY3DPEHPK3PXP"];

/** 为每条绑定计算验证码的时刻（毫秒）。 */
const BINDING_TIMES = [
  1700000000000, 1700000009999, 1700000010000, 2000000000000,
];

/** 远期 token 的有效期。 */
const FAR_FUTURE = "36500d";

/** 用户名到明文密码的映射。 */
const PASSWORDS = {
  admin: "admin123",
  ...Object.fromEntries(EXTRA_USERS.map((u) => [u.username, u.password])),
};

/** 通过 HTTP 登录并返回 token 对。 */
async function login(port, username) {
  const res = await common.jsonCall(port, "POST", "/auth/login", {
    body: { username, password: PASSWORDS[username] },
    expect: 200,
  });
  return res.body;
}

/** 通过 HTTP 创建一条绑定并转成 legacyBindings 条目的骨架。 */
async function createBinding(
  port,
  token,
  platformIds,
  [username, platformName, accountName, secret],
) {
  const res = await common.jsonCall(port, "POST", "/user-platforms", {
    token,
    body: { platformId: platformIds[platformName], accountName, secret },
    expect: 201,
  });
  await common.sleep(5);
  return {
    id: res.body.id,
    username,
    userId: res.body.userId,
    platformId: res.body.platformId,
    platformName: res.body.platform.name,
    accountName: res.body.accountName,
    secret,
  };
}

/** 阶段一：迁移、seed 并用仓库代码创建额外用户。 */
async function createUsers() {
  common.removeDatabase(common.LEGACY_DB_PATH);
  fs.mkdirSync(common.TESTDATA_DIR, { recursive: true });
  const env = common.buildEnv(common.LEGACY_DB_PATH);
  common.runPrisma(["migrate", "deploy"], env);
  common.runPrisma(["db", "seed"], env);
  const ctx = await common.openContext();
  const authRepo = ctx.get("auth/auth.repository", "AuthRepository");
  for (const user of EXTRA_USERS) {
    await authRepo.createUser({
      username: user.username,
      password: await bcrypt.hash(user.password, 10),
    });
    await common.sleep(5);
  }
  await ctx.close();
}

/** 阶段二：用测试密钥的真实服务创建平台与绑定。 */
async function populateOverHttp() {
  const server = await common.startServer(common.LEGACY_DB_PATH);
  try {
    const admin = await login(server.port, "admin");
    for (const name of EXTRA_PLATFORMS) {
      await common.jsonCall(server.port, "POST", "/platforms", {
        token: admin.accessToken,
        body: { name },
        expect: 201,
      });
      await common.sleep(5);
    }
    const list = await common.jsonCall(
      server.port,
      "GET",
      "/platforms?limit=100",
      { token: admin.accessToken, expect: 200 },
    );
    if (list.body.total !== 12)
      throw new Error(`平台总数应为 12，实为 ${list.body.total}`);
    const platformIds = Object.fromEntries(
      list.body.platforms.map((p) => [p.name, p.id]),
    );
    const tokens = {
      admin: admin.accessToken,
      alice: (await login(server.port, "alice")).accessToken,
      carol: (await login(server.port, "carol")).accessToken,
    };
    const bindings = [];
    for (const def of BINDINGS)
      bindings.push(
        await createBinding(server.port, tokens[def[0]], platformIds, def),
      );
    return { bindings, platformIds };
  } finally {
    await server.stop();
  }
}

/** 阶段三：用另一把密钥的真实服务为 bob 创建无法解密的绑定。 */
async function populateBobWithOtherKey(platformIds) {
  const server = await common.startServer(common.LEGACY_DB_PATH, {
    ENCRYPTION_KEY: common.OTHER_ENCRYPTION_KEY,
  });
  try {
    const bob = await login(server.port, "bob");
    return await createBinding(
      server.port,
      bob.accessToken,
      platformIds,
      BOB_BINDING,
    );
  } finally {
    await server.stop();
  }
}

/** 签发一个 token 并整理成 golden tokens 条目。 */
function tokenEntry(label, kind, secret, algorithm, token) {
  return { label, kind, secret, algorithm, token, payload: jwt.decode(token) };
}

/** 阶段四：停用 carol、签发 token、写定 refreshToken 并计算绑定验证码。 */
async function finalizeWithContext(bindings) {
  const ctx = await common.openContext();
  const authRepo = ctx.get("auth/auth.repository", "AuthRepository");
  const usersRepo = ctx.get("users/users.repository", "UsersRepository");
  const upRepo = ctx.get(
    "user-platforms/user-platforms.repository",
    "UserPlatformsRepository",
  );
  const jwtService = ctx.app.get(JwtService, { strict: false });
  const { jwtSecret, jwtRefreshSecret } = common.TEST_CONFIG;

  const users = {};
  for (const username of Object.keys(PASSWORDS))
    users[username] = await authRepo.findUserByUsername(username);
  await usersRepo.update(users.carol.id, { isActive: false });
  users.carol = await authRepo.findUserById(users.carol.id);

  const tokens = [];
  for (const username of ["admin", "alice", "carol"]) {
    const payload = { sub: users[username].id, username };
    tokens.push(
      tokenEntry(
        `${username}-access-far-future`,
        "access",
        jwtSecret,
        "HS256",
        jwtService.sign(payload, { expiresIn: FAR_FUTURE }),
      ),
    );
    tokens.push(
      tokenEntry(
        `${username}-refresh-far-future`,
        "refresh",
        jwtRefreshSecret,
        "HS256",
        jwtService.sign(payload, {
          secret: jwtRefreshSecret,
          expiresIn: FAR_FUTURE,
        }),
      ),
    );
  }
  const adminPayload = { sub: users.admin.id, username: "admin" };
  const expired = { ...adminPayload, iat: 1600000000, exp: 1600001800 };
  const farExp = { expiresIn: FAR_FUTURE };
  tokens.push(
    tokenEntry(
      "admin-access-expired",
      "access",
      jwtSecret,
      "HS256",
      jwt.sign(expired, jwtSecret),
    ),
  );
  tokens.push(
    tokenEntry(
      "admin-refresh-expired",
      "refresh",
      jwtRefreshSecret,
      "HS256",
      jwt.sign(expired, jwtRefreshSecret),
    ),
  );
  tokens.push(
    tokenEntry(
      "admin-access-other-secret",
      "access",
      "other-secret",
      "HS256",
      jwt.sign(adminPayload, "other-secret", farExp),
    ),
  );
  tokens.push(
    tokenEntry(
      "admin-refresh-other-secret",
      "refresh",
      "other-secret",
      "HS256",
      jwt.sign(adminPayload, "other-secret", farExp),
    ),
  );
  for (const algorithm of ["HS384", "HS512"]) {
    tokens.push(
      tokenEntry(
        `admin-access-${algorithm.toLowerCase()}`,
        "access",
        jwtSecret,
        algorithm,
        jwt.sign(adminPayload, jwtSecret, { ...farExp, algorithm }),
      ),
    );
    tokens.push(
      tokenEntry(
        `admin-refresh-${algorithm.toLowerCase()}`,
        "refresh",
        jwtRefreshSecret,
        algorithm,
        jwt.sign(adminPayload, jwtRefreshSecret, { ...farExp, algorithm }),
      ),
    );
  }
  tokens.push(
    tokenEntry(
      "admin-access-none",
      "access",
      "",
      "none",
      jwt.sign(adminPayload, null, { ...farExp, algorithm: "none" }),
    ),
  );
  tokens.push(
    tokenEntry(
      "admin-refresh-none",
      "refresh",
      "",
      "none",
      jwt.sign(adminPayload, null, { ...farExp, algorithm: "none" }),
    ),
  );
  for (const entry of tokens.filter((t) => t.kind === "refresh")) {
    try {
      jwtService.verify(entry.token, { secret: jwtRefreshSecret });
      entry.acceptedByNode = true;
    } catch {
      entry.acceptedByNode = false;
    }
  }

  const tokenOf = (label) => tokens.find((t) => t.label === label).token;
  await authRepo.updateRefreshToken(
    users.alice.id,
    tokenOf("alice-refresh-far-future"),
  );
  await authRepo.updateRefreshToken(
    users.carol.id,
    tokenOf("carol-refresh-far-future"),
  );
  await authRepo.updateRefreshToken(users.bob.id, null);

  for (const binding of bindings) {
    let secret;
    try {
      secret = await upRepo.getDecryptedSecret(binding.id);
    } catch {
      binding.decryptable = false;
      continue;
    }
    if (secret !== binding.secret)
      throw new Error(`绑定 ${binding.id} 解密结果与提交原文不一致`);
    binding.decryptable = true;
    binding.codes = BINDING_TIMES.map((timeMs) => ({
      timeMs,
      code: common.totpCode(secret, timeMs),
    }));
  }
  await ctx.close();

  const legacyUsers = Object.keys(PASSWORDS).map((username) => ({
    id: users[username].id,
    username,
    password: PASSWORDS[username],
    isActive: username !== "carol",
  }));
  return { tokens, legacyUsers };
}

/** 阶段五：在 legacy.db 副本上用真实 HTTP 判定 access 类 token 是否被接受。 */
async function checkAccessTokens(tokens) {
  const dir = common.makeTempDir("webtotp-golden-");
  const copy = path.join(dir, "legacy.db");
  fs.copyFileSync(common.LEGACY_DB_PATH, copy);
  const server = await common.startServer(copy);
  try {
    for (const entry of tokens.filter((t) => t.kind === "access")) {
      const res = await common.httpRequest(server.port, {
        method: "GET",
        path: "/users/profile",
        headers: { authorization: `Bearer ${entry.token}` },
      });
      if (res.status !== 200 && res.status !== 401)
        throw new Error(`${entry.label} 返回了意外状态 ${res.status}`);
      entry.acceptedByNode = res.status === 200;
    }
  } finally {
    await server.stop();
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

/** 生成 legacy.db 并把 tokens、legacyUsers、legacyBindings 写回 golden.json。 */
async function main() {
  const golden = common.readJson(common.GOLDEN_PATH);
  await createUsers();
  const { bindings, platformIds } = await populateOverHttp();
  bindings.push(await populateBobWithOtherKey(platformIds));
  const { tokens, legacyUsers } = await finalizeWithContext(bindings);
  await checkAccessTokens(tokens);
  const order = [
    "label",
    "kind",
    "secret",
    "algorithm",
    "token",
    "payload",
    "acceptedByNode",
  ];
  golden.tokens = tokens.map((t) =>
    Object.fromEntries(order.map((k) => [k, t[k]])),
  );
  golden.legacyUsers = legacyUsers;
  golden.legacyBindings = bindings.map((b) => {
    const { codes, ...rest } = b;
    return codes ? { ...rest, codes } : rest;
  });
  common.writeJson(common.GOLDEN_PATH, golden);
  const leftovers = common.sidecarFiles(common.LEGACY_DB_PATH);
  if (leftovers.length)
    throw new Error(`legacy.db 旁存在附属文件: ${leftovers.join(", ")}`);
  console.log(
    `legacy.db 已生成：${legacyUsers.length} 个用户，${bindings.length} 条绑定，${tokens.length} 个 token`,
  );
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
