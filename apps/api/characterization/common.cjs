"use strict";

const fs = require("fs");
const os = require("os");
const path = require("path");
const http = require("http");
const net = require("net");
const crypto = require("crypto");
const { spawn, execFileSync } = require("child_process");

/** apps/api 目录的绝对路径。 */
const API_DIR = path.resolve(__dirname, "..");

/** 特征化产物输出目录。 */
const TESTDATA_DIR = path.join(API_DIR, "testdata");

/** golden.json 的路径。 */
const GOLDEN_PATH = path.join(TESTDATA_DIR, "golden.json");

/** legacy.db 的路径。 */
const LEGACY_DB_PATH = path.join(TESTDATA_DIR, "legacy.db");

/** contract.json 的路径。 */
const CONTRACT_PATH = path.join(TESTDATA_DIR, "contract.json");

/** 仅用于测试的固定密钥配置。 */
const TEST_CONFIG = {
  encryptionKey: "0123456789abcdef0123456789abcdef",
  jwtSecret: "golden-jwt-secret",
  jwtRefreshSecret: "golden-refresh-secret",
};

/** 用来制造"无法解密"绑定的另一把加密密钥。 */
const OTHER_ENCRYPTION_KEY = "ffffffffffffffffffffffffffffffff";

/** 采集时必须从环境中去掉的变量。 */
const REMOVED_ENV = [
  "JWT_EXPIRES_IN",
  "FRONTEND_URL",
  "NODE_ENV",
  "PORT",
  "DATABASE_URL",
];

/** SQLite 可能遗留的附属文件后缀。 */
const SIDECAR_SUFFIXES = ["-journal", "-wal", "-shm"];

/** 基于当前进程环境构造 Node 后端所需的测试环境变量。 */
function buildEnv(databasePath, overrides = {}) {
  const env = { ...process.env };
  for (const name of REMOVED_ENV) delete env[name];
  return {
    ...env,
    ENCRYPTION_KEY: TEST_CONFIG.encryptionKey,
    JWT_SECRET: TEST_CONFIG.jwtSecret,
    JWT_REFRESH_SECRET: TEST_CONFIG.jwtRefreshSecret,
    DATABASE_URL: `file:${databasePath}`,
    CHECKPOINT_DISABLE: "1",
    PRISMA_HIDE_UPDATE_MESSAGE: "1",
    ...overrides,
  };
}

/** 把构造好的环境变量写入当前进程，供进程内加载编译产物使用。 */
function applyEnv(env) {
  for (const name of REMOVED_ENV) delete process.env[name];
  Object.assign(process.env, env);
}

/** 以 2 空格缩进加末尾换行写出 JSON 文件。 */
function writeJson(filePath, value) {
  fs.mkdirSync(path.dirname(filePath), { recursive: true });
  fs.writeFileSync(filePath, `${JSON.stringify(value, null, 2)}\n`);
}

/** 读取并解析 JSON 文件。 */
function readJson(filePath) {
  return JSON.parse(fs.readFileSync(filePath, "utf8"));
}

/** 等待指定毫秒数。 */
function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

/** 计算文件的 sha256 十六进制摘要。 */
function sha256File(filePath) {
  return crypto
    .createHash("sha256")
    .update(fs.readFileSync(filePath))
    .digest("hex");
}

/** 列出数据库文件旁边存在的 SQLite 附属文件。 */
function sidecarFiles(databasePath) {
  return SIDECAR_SUFFIXES.map((suffix) => databasePath + suffix).filter((p) =>
    fs.existsSync(p),
  );
}

/** 删除数据库文件及其附属文件。 */
function removeDatabase(databasePath) {
  for (const p of [
    databasePath,
    ...SIDECAR_SUFFIXES.map((s) => databasePath + s),
  ]) {
    fs.rmSync(p, { force: true });
  }
}

/** 加载编译产物 dist 下的模块。 */
function requireDist(relativePath) {
  return require(path.join(API_DIR, "dist", relativePath));
}

/** 加载 @nestjs/jwt 与 passport-jwt 共用的 jsonwebtoken 实例。 */
function requireJsonwebtoken() {
  const nestJwtDir = path.dirname(
    require.resolve("@nestjs/jwt/package.json", { paths: [API_DIR] }),
  );
  return require(require.resolve("jsonwebtoken", { paths: [nestJwtDir] }));
}

/** 加载 speakeasy 依赖的 base32.js 实例。 */
function requireBase32() {
  const speakeasyDir = path.dirname(
    require.resolve("speakeasy/package.json", { paths: [API_DIR] }),
  );
  return require(require.resolve("base32.js", { paths: [speakeasyDir] }));
}

/** 按 user-platforms.service.ts 的调用方式计算 TOTP 验证码。 */
function totpCode(secret, timeMs) {
  const speakeasy = require(require.resolve("speakeasy", { paths: [API_DIR] }));
  return speakeasy.totp({
    secret,
    encoding: "base32",
    time: timeMs / 1000,
    step: 30,
  });
}

/** 在 apps/api 下运行 Prisma CLI。 */
function runPrisma(args, env) {
  execFileSync(path.join(API_DIR, "node_modules", ".bin", "prisma"), args, {
    cwd: API_DIR,
    env,
    stdio: ["ignore", "inherit", "inherit"],
  });
}

/** 用编译产物创建 Nest 应用上下文并返回取 provider 的便捷接口。 */
async function openContext() {
  const { NestFactory } = require(
    require.resolve("@nestjs/core", { paths: [API_DIR] }),
  );
  const { AppModule } = requireDist("app.module");
  const app = await NestFactory.createApplicationContext(AppModule, {
    logger: ["error"],
  });
  return {
    app,
    get: (relativePath, exportName) =>
      app.get(requireDist(relativePath)[exportName], { strict: false }),
    close: () => app.close(),
  };
}

/** 申请一个当前空闲的本地 TCP 端口。 */
function freePort() {
  return new Promise((resolve, reject) => {
    const server = net.createServer();
    server.once("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const { port } = server.address();
      server.close(() => resolve(port));
    });
  });
}

/** 发送一次 HTTP 请求并返回状态码、小写键响应头与原始响应文本。 */
function httpRequest(
  port,
  { method, path: requestPath, headers = {}, bodyText },
) {
  return new Promise((resolve, reject) => {
    const finalHeaders = { ...headers };
    if (bodyText !== undefined)
      finalHeaders["content-length"] = String(Buffer.byteLength(bodyText));
    const req = http.request(
      {
        host: "127.0.0.1",
        port,
        method,
        path: requestPath,
        headers: finalHeaders,
        agent: false,
      },
      (res) => {
        const chunks = [];
        res.on("data", (chunk) => chunks.push(chunk));
        res.on("end", () => {
          const responseHeaders = {};
          for (let i = 0; i < res.rawHeaders.length; i += 2) {
            const key = res.rawHeaders[i].toLowerCase();
            const value = res.rawHeaders[i + 1];
            responseHeaders[key] =
              key in responseHeaders
                ? `${responseHeaders[key]}, ${value}`
                : value;
          }
          resolve({
            status: res.statusCode,
            headers: responseHeaders,
            rawBody: Buffer.concat(chunks).toString("utf8"),
          });
        });
        res.on("error", reject);
      },
    );
    req.on("error", reject);
    if (bodyText !== undefined) req.write(bodyText);
    req.end();
  });
}

/** 发送 JSON 请求并在状态码不符合预期时抛出带上下文的错误。 */
async function jsonCall(
  port,
  method,
  requestPath,
  { token, body, expect } = {},
) {
  const headers = {};
  if (token) headers.authorization = `Bearer ${token}`;
  let bodyText;
  if (body !== undefined) {
    headers["content-type"] = "application/json";
    bodyText = JSON.stringify(body);
  }
  const res = await httpRequest(port, {
    method,
    path: requestPath,
    headers,
    bodyText,
  });
  if (expect !== undefined && res.status !== expect) {
    throw new Error(
      `${method} ${requestPath} 期望 ${expect} 实得 ${res.status}: ${res.rawBody}`,
    );
  }
  return {
    status: res.status,
    body: res.rawBody ? JSON.parse(res.rawBody) : null,
  };
}

/** 以子进程启动真实入口 node dist/main.js，就绪后返回端口与停止函数。 */
async function startServer(databasePath, overrides = {}) {
  const port = await freePort();
  const env = buildEnv(databasePath, { ...overrides, PORT: String(port) });
  const child = spawn(
    process.execPath,
    [path.join(API_DIR, "dist", "main.js")],
    {
      cwd: API_DIR,
      env,
      stdio: ["ignore", "pipe", "pipe"],
    },
  );
  const logs = [];
  child.stdout.on("data", (d) => logs.push(d.toString()));
  child.stderr.on("data", (d) => logs.push(d.toString()));
  const exited = new Promise((resolve) =>
    child.once("exit", (code, signal) => resolve({ code, signal })),
  );
  let ready = false;
  for (let attempt = 0; attempt < 200 && !ready; attempt++) {
    if (child.exitCode !== null) break;
    try {
      await httpRequest(port, { method: "GET", path: "/__ready" });
      ready = true;
    } catch {
      await sleep(50);
    }
  }
  if (!ready) {
    child.kill("SIGKILL");
    throw new Error(`node dist/main.js 未能启动:\n${logs.join("")}`);
  }
  return {
    port,
    logs,
    stop: async () => {
      child.kill("SIGTERM");
      return exited;
    },
  };
}

/** 创建一个临时目录。 */
function makeTempDir(prefix) {
  return fs.mkdtempSync(path.join(os.tmpdir(), prefix));
}

module.exports = {
  API_DIR,
  TESTDATA_DIR,
  GOLDEN_PATH,
  LEGACY_DB_PATH,
  CONTRACT_PATH,
  TEST_CONFIG,
  OTHER_ENCRYPTION_KEY,
  buildEnv,
  applyEnv,
  writeJson,
  readJson,
  sleep,
  sha256File,
  sidecarFiles,
  removeDatabase,
  requireDist,
  requireJsonwebtoken,
  requireBase32,
  totpCode,
  runPrisma,
  openContext,
  freePort,
  httpRequest,
  jsonCall,
  startServer,
  makeTempDir,
};
