const fs = require('node:fs');
const path = require('node:path');

/** 精确三段式版本号。 */
const SEMVER = /^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$/;

/** 读取 go.mod 中 toolchain 行声明的 Go 版本。 */
const goToolchain = goMod => /^toolchain[ \t]+go(\S+)[ \t]*$/m.exec(goMod ?? '')?.[1];

/** 读取 .nvmrc 中去掉前导 v 与首尾空白后的 Node 版本。 */
const nodeVersion = nvmrc => (nvmrc ?? '').trim().replace(/^v/, '');

/** 列出 Dockerfile 中基于指定镜像的各 FROM 阶段的标签。 */
function stageTags(dockerfile, image) {
  const re = new RegExp(`^[ \\t]*FROM[ \\t]+(?:--platform=\\S+[ \\t]+)?(?:docker\\.io/)?(?:library/)?${image}(?::([^\\s@]+))?(?:@\\S+)?(?:[ \\t]+AS[ \\t]+\\S+)?[ \\t]*$`, 'gim');
  return [...dockerfile.matchAll(re)].map(m => m[1] ?? '');
}

/** 校验 go.mod、web/.nvmrc 与 Dockerfile 的 Go、Node 版本一致，返回错误列表。 */
function check({goMod, nvmrc, dockerfile}) {
  const errors = [];
  const go = goToolchain(goMod);
  if (goMod == null) errors.push('go.mod is missing');
  else if (!go) errors.push('go.mod must declare "toolchain goX.Y.Z"');
  else if (!SEMVER.test(go)) errors.push(`go.mod toolchain must be an exact goX.Y.Z; found go${go}`);
  const node = nodeVersion(nvmrc);
  if (nvmrc == null) errors.push('web/.nvmrc is missing');
  else if (!SEMVER.test(node)) errors.push(`web/.nvmrc must hold an exact X.Y.Z Node version; found ${JSON.stringify(nvmrc)}`);
  if (dockerfile == null) return [...errors, 'docker/Dockerfile is missing'];
  for (const [image, label, source, expected] of [['golang', 'Go', 'go.mod toolchain', go], ['node', 'Node', 'web/.nvmrc', node]]) {
    const tags = stageTags(dockerfile, image);
    if (tags.length !== 1) {
      errors.push(`docker/Dockerfile must have exactly one FROM ${image}:<X.Y.Z>-... stage; found ${tags.length}`);
      continue;
    }
    const version = tags[0].split('-')[0];
    if (!SEMVER.test(version)) errors.push(`docker/Dockerfile ${image} tag must start with an exact X.Y.Z; found ${JSON.stringify(tags[0])}`);
    else if (SEMVER.test(expected ?? '') && version !== expected)
      errors.push(`${label} version mismatch: docker/Dockerfile ${image} stage uses ${version}, ${source} declares ${expected}`);
  }
  return errors;
}

if (require.main === module) {
  const root = path.join(__dirname, '..', '..');
  const read = file => {
    try {
      return fs.readFileSync(path.join(root, file), 'utf8');
    } catch (e) {
      if (e.code === 'ENOENT') return null;
      throw e;
    }
  };
  const files = {goMod: read('go.mod'), nvmrc: read('web/.nvmrc'), dockerfile: read('docker/Dockerfile')};
  const errors = check(files);
  if (errors.length) {
    for (const e of errors) console.log(`::error::${e}`);
    process.exitCode = 1;
  } else {
    console.log(`Toolchains agree: Go ${goToolchain(files.goMod)} and Node ${nodeVersion(files.nvmrc)} match docker/Dockerfile`);
  }
}
module.exports = { check };
