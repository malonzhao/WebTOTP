"use strict";

const common = require("./common.cjs");

/** totp-bindings spec 中的参考值。 */
const TOTP_REFERENCES = [
  ["JBSWY3DPEHPK3PXP", "324550"],
  ["jbswy3dpehpk3pxp", "324550"],
  ["JBSWY3DPEHPK3PXPJBSWY3DPEH", "619733"],
  ["JBSWY3DPEHPK3PXPJBSWY3DPEH======", "619733"],
  ["JBSWY3DPEHPK3PX1", "582125"],
  ["JBSWY3DPEHPK3PXI", "582125"],
  ["JBSW Y3DP EHPK 3PXP", "035672"],
];

/** RFC 6238 附录 B 中 SHA-1 种子的 8 位参考值（取末 6 位比较）。 */
const RFC6238_SHA1 = [
  [59000, "94287082"],
  [1111111109000, "07081804"],
  [1234567890000, "89005924"],
  [2000000000000, "69279037"],
  [20000000000000, "65353130"],
];

/** 16 条路由：方法、客户端路径模式与匹配正则。 */
const ROUTES = [
  ["POST", "/api/auth/login", /^\/api\/auth\/login\/?$/],
  ["POST", "/api/auth/refresh", /^\/api\/auth\/refresh\/?$/],
  ["POST", "/api/auth/logout", /^\/api\/auth\/logout\/?$/],
  ["GET", "/api/users/profile", /^\/api\/users\/profile\/?$/],
  ["PATCH", "/api/users/password", /^\/api\/users\/password\/?$/],
  ["PATCH", "/api/users/username", /^\/api\/users\/username\/?$/],
  ["GET", "/api/platforms", /^\/api\/platforms\/?$/],
  ["GET", "/api/platforms/:id", /^\/api\/platforms\/[^/]+\/?$/],
  ["POST", "/api/platforms", /^\/api\/platforms\/?$/],
  ["PUT", "/api/platforms/:id", /^\/api\/platforms\/[^/]+\/?$/],
  ["DELETE", "/api/platforms/:id", /^\/api\/platforms\/[^/]+\/?$/],
  ["GET", "/api/user-platforms", /^\/api\/user-platforms\/?$/],
  ["POST", "/api/user-platforms", /^\/api\/user-platforms\/?$/],
  ["DELETE", "/api/user-platforms/:id", /^\/api\/user-platforms\/[^/]+\/?$/],
  [
    "POST",
    "/api/user-platforms/otp/batch",
    /^\/api\/user-platforms\/otp\/batch\/?$/,
  ],
  [
    "POST",
    "/api/user-platforms/:id/otp",
    /^\/api\/user-platforms\/[^/]+\/otp\/?$/,
  ],
];

/** 打印 TOTP 参考值与 RFC 6238 向量的自检结果。 */
function checkTotp(golden) {
  console.log("== TOTP 参考值自检（@1700000000000）");
  let ok = true;
  for (const [secret, expected] of TOTP_REFERENCES) {
    const entry = golden.totp.find(
      (t) => t.secret === secret && t.timeMs === 1700000000000,
    );
    const actual = entry ? entry.code : "(缺失)";
    const pass = actual === expected;
    ok = ok && pass;
    console.log(
      `${pass ? "OK  " : "FAIL"} ${JSON.stringify(secret).padEnd(36)} 期望 ${expected} 实得 ${actual}`,
    );
  }
  console.log("== RFC 6238 SHA-1 向量自检（取末 6 位）");
  for (const [timeMs, eight] of RFC6238_SHA1) {
    const entry = golden.totp.find(
      (t) => t.label === "rfc6238-sha1-seed" && t.timeMs === timeMs,
    );
    const pass = entry && entry.code === eight.slice(-6);
    ok = ok && pass;
    console.log(
      `${pass ? "OK  " : "FAIL"} ${String(timeMs).padEnd(16)} 期望 ${eight.slice(-6)} 实得 ${entry ? entry.code : "(缺失)"}`,
    );
  }
  return ok;
}

/** 打印 16 条路由的成功/错误响应条数与状态码集合。 */
function checkCoverage(contract) {
  const rows = ROUTES.map(([method, pattern]) => ({
    method,
    pattern,
    success: 0,
    error: 0,
  }));
  let unmatched = 0;
  const statuses = new Set();
  for (const e of contract.exchanges) {
    statuses.add(e.response.status);
    const pathOnly = e.request.path.split("?")[0];
    const idx = ROUTES.findIndex(
      ([method, , re]) => method === e.request.method && re.test(pathOnly),
    );
    if (
      idx === -1 ||
      (e.response.status === 404 &&
        /^Cannot /.test(String(e.response.body && e.response.body.message)))
    ) {
      unmatched += 1;
      continue;
    }
    if (e.response.status >= 200 && e.response.status < 300)
      rows[idx].success += 1;
    else if (e.response.status >= 400) rows[idx].error += 1;
  }
  console.log("== 路由覆盖（成功 2xx / 错误 >=400）");
  let ok = true;
  for (const r of rows) {
    const pass = r.success > 0 && r.error > 0;
    ok = ok && pass;
    console.log(
      `${pass ? "OK  " : "FAIL"} ${r.method.padEnd(7)}${r.pattern.padEnd(34)}${String(r.success).padStart(4)} /${String(r.error).padStart(4)}`,
    );
  }
  console.log(
    `未命中任何路由的交互（未知路径、方法不匹配、OPTIONS 预检）: ${unmatched}`,
  );
  console.log(`交互总数: ${contract.exchanges.length}`);
  console.log(
    `出现过的状态码: ${[...statuses].sort((a, b) => a - b).join(", ")}`,
  );
  return ok;
}

/** 读取产物并执行全部自检，任一失败则以非零状态退出。 */
function main() {
  const golden = common.readJson(common.GOLDEN_PATH);
  const contract = common.readJson(common.CONTRACT_PATH);
  const totpOk = checkTotp(golden);
  const coverageOk = checkCoverage(contract);
  const leftovers = common.sidecarFiles(common.LEGACY_DB_PATH);
  console.log(
    `legacy.db 附属文件: ${leftovers.length ? leftovers.join(", ") : "无"}`,
  );
  console.log(`legacy.db sha256: ${common.sha256File(common.LEGACY_DB_PATH)}`);
  if (!totpOk || !coverageOk || leftovers.length) process.exit(1);
}

main();
