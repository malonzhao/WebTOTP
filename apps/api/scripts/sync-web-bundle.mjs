import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

/** apps/api 目录的绝对路径。 */
const apiDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

/** 仓库根目录的绝对路径。 */
const repoDir = path.resolve(apiDir, '..', '..');

/** Web 应用构建产物目录。 */
const sourceDir = path.join(repoDir, 'apps', 'web', 'dist');

/** Go 服务器内嵌 Web 产物的目录。 */
const targetDir = path.join(apiDir, 'internal', 'webui', 'bundle');

/** 同步时保留的占位文件名。 */
const placeholder = '.gitkeep';

/** 递归复制 from 目录的内容到 to 目录，返回复制的文件数。 */
function copyTree(from, to) {
  fs.mkdirSync(to, { recursive: true });
  let count = 0;
  for (const entry of fs.readdirSync(from, { withFileTypes: true })) {
    const src = path.join(from, entry.name);
    const dest = path.join(to, entry.name);
    if (entry.isDirectory()) {
      count += copyTree(src, dest);
    } else if (entry.isFile()) {
      fs.copyFileSync(src, dest);
      count += 1;
    } else {
      throw new Error(`Unsupported entry in web build output: ${src}`);
    }
  }
  return count;
}

if (!fs.existsSync(path.join(sourceDir, 'index.html'))) {
  console.error(`No web build found at ${path.join(sourceDir, 'index.html')}. Build the web app first: pnpm -F @webtotp/web build`);
  process.exit(1);
}

fs.mkdirSync(targetDir, { recursive: true });
for (const name of fs.readdirSync(targetDir)) {
  if (name !== placeholder) {
    fs.rmSync(path.join(targetDir, name), { recursive: true, force: true });
  }
}

const copied = copyTree(sourceDir, targetDir);
console.log(`Synced ${copied} files from ${path.relative(repoDir, sourceDir)} to ${path.relative(repoDir, targetDir)}`);
