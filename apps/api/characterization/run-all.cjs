"use strict";

const fs = require("fs");
const path = require("path");
const { execFileSync } = require("child_process");
const common = require("./common.cjs");

/** 仓库根目录。 */
const REPO_ROOT = path.resolve(common.API_DIR, "..", "..");

/** 按顺序执行的采集与自检脚本。 */
const STEPS = ["golden.cjs", "legacy-db.cjs", "contract.cjs", "check.cjs"];

/** 运行一条命令并把输出直接透传到当前终端。 */
function run(file, args, cwd) {
  console.log(`\n$ ${[path.basename(file), ...args].join(" ")}`);
  execFileSync(file, args, { cwd, stdio: "inherit" });
}

/** 从干净状态生成 Prisma 客户端、构建编译产物并重新采集全部特征化产物。 */
function main() {
  run("pnpm", ["-F", "@webtotp/api", "prisma:generate"], REPO_ROOT);
  run("pnpm", ["-F", "@webtotp/api", "build"], REPO_ROOT);
  common.removeDatabase(common.LEGACY_DB_PATH);
  fs.rmSync(common.GOLDEN_PATH, { force: true });
  fs.rmSync(common.CONTRACT_PATH, { force: true });
  for (const step of STEPS)
    run(process.execPath, [path.join(__dirname, step)], common.API_DIR);
}

main();
