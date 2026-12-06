# 参与贡献 WebTOTP

[English](CONTRIBUTING.md) | 简体中文

本指南说明从克隆仓库到 PR 合并的本地开发流程。更新本文档时，请同步更新英文和简体中文两个版本。

## 1. 环境要求

| 工具 | 版本 | 固定位置 |
| --- | --- | --- |
| Go | 1.27.4 | `go.mod`（`toolchain`） |
| Node.js | 22.23.5 | `web/.nvmrc` |
| npm、make、git | 较新版本即可 | — |
| Docker | 可选，用于测试镜像 | `docker/Dockerfile` |
| GitHub CLI（`gh`） | 可选，用于创建 PR | — |

使用 nvm 时，在 `web/` 目录下执行 `nvm use` 即可切换到固定的 Node.js 版本。

## 2. 获取代码

```bash
# 没有仓库写权限的贡献者：先在 GitHub 上 Fork，再克隆自己的 Fork
git clone https://github.com/<you>/WebTOTP.git
cd WebTOTP
git remote add upstream https://github.com/malonzhao/WebTOTP.git
```

## 3. 初始化环境（仅首次）

```bash
make deps              # npm --prefix web ci + go mod download
cp .env.example .env   # 已有 .env 时跳过
```

编辑仓库根目录的 `.env`：

- `ENCRYPTION_KEY`：UTF-8 下恰好 32 字节，例如 `openssl rand -hex 16`。
- `JWT_SECRET` 和 `JWT_REFRESH_SECRET`：各至少 32 字节且互不相同，分别执行一次 `openssl rand -hex 32` 生成。
- `DATABASE_URL`：可写的本地 SQLite 路径，相对路径以仓库根目录为基准。
- `ADMIN_PASSWORD`（可选，至少 12 个字符）：新建数据库时 `admin` 账号的密码；不设置时，启动日志会输出一次随机生成的密码。

只要任一密钥仍是 `CHANGE_ME_` 开头的示例值，服务端就会拒绝创建新数据库。`.env` 已被 git 忽略，切勿提交。开发服务器的可选配置写在 `web/.env`（参见 `web/.env.example`）。

## 4. 本地运行

```bash
make dev
```

- Web：<http://localhost:5173>（打开这个地址，它会把 `/api` 请求转发给 API）
- API：<http://localhost:8080>

用 `admin` 账号登录。若 8080 端口被占用，在 `.env` 中设置 `PORT`，并让开发服务器指向它，例如在 `web/.env` 中写 `VITE_API_PROXY_TARGET=http://localhost:8081`。要从局域网其他设备访问，设置 `VITE_DEV_HOST=0.0.0.0`。

如需分别启动前后端，使用 `make dev-api` 和 `make dev-web`。

## 5. 在分支上开发

从最新的 `main` 拉分支，不要直接在 `main` 上提交：

```bash
git switch main
git pull upstream main          # 直接克隆主仓库时用 origin main
git switch -c feat/<short-name>
```

| 前缀 | 用途 | 合并后发布 |
| --- | --- | --- |
| `feat/` | 新功能或行为变更 | minor |
| `fix/` | 缺陷修复 | patch |
| `refactor/` | 不改变行为的重构 | patch |
| `test/` | 仅测试 | 不发布 |
| `doc/` | 仅文档 | 不发布 |
| `chore/` | 工具、依赖、日常维护 | 不发布 |

一个分支只做一件事。不要使用 `codex/*` 分支。

每次合入 `main` 都可能发布版本。版本号由最新的发布标签和其后合并的 PR 决定：PR 标题以 `BREAKING` 开头时发布 major 版本，否则按上表由分支前缀决定，`build/`、`deps/` 和 Dependabot 的 `dependabot/` 分支发布 patch 版本，其他前缀不发布。维护者可以给 PR 打 `release:major`、`release:minor`、`release:patch`、`release:none` 中的一个标签来覆盖它的级别。

涉及用户可见行为或 API 的变更使用 [OpenSpec](https://github.com/Fission-AI/OpenSpec) 规划：提案、设计、增量规格和任务清单放在 `openspec/changes/<name>/`，归档后同步到 `openspec/specs/`。小修复和纯文档改动无需变更提案。

## 6. 约定

- **格式与静态检查**：Go 代码须通过 `gofmt` 和 `go vet`；前端代码须通过 ESLint 且零警告，`npm --prefix web run lint:fix` 可自动修复部分问题。
- **依赖**：新增依赖前先在 issue 或 PR 中讨论，并一并提交更新后的 `go.sum` 或 `web/package-lock.json`。
- **工具链**：修改 Go 或 Node.js 版本时，同时更新 `go.mod`、`web/.nvmrc` 和 `docker/Dockerfile` 的基础镜像，三者不一致时 CI 会失败。
- **版本号**：版本号只来自发布标签，不要新增版本文件或在源码中修改版本号，`web/package.json` 的版本保持 `0.0.0`。`make build` 注入最近的 `v*` 标签，取不到标签时为 `dev`。
- **文档**：修改了 `README.md` 描述的行为时，在同一个 PR 中同步更新 `README.zh-CN.md`。
- **敏感信息**：切勿提交 `.env`、数据库文件或真实的 TOTP 密钥，测试数据放在 `testdata/`。

## 7. 推送前验证

在仓库根目录执行与 CI 相同的检查：

```bash
make lint    # go vet、gofmt 检查、ESLint
make test    # go test ./... 与前端测试
make build   # 前端构建、内嵌产物、bin/webtotp
```

视改动范围补充：

- **运行构建产物**：`./bin/webtotp` 在 8080 端口同时提供 API 和内嵌的 Web 应用。
- **模糊测试解析器**：`go test -run '^$' -fuzz '^FuzzParseDotEnv$' -fuzztime 30s ./internal/config/`（每次只能跑一个目标；失败输入会写入该包的 `testdata/fuzz/`，之后随 `go test` 一起运行）。
- **Docker 镜像**（改动 `docker/`、依赖或工具链文件时）：`docker build -f docker/Dockerfile -t webtotp:dev .`（镜像报告的版本为 `dev`）
- **UI 改动**：在浏览器中走查受影响的页面，包括键盘操作、窄屏与宽屏、浅色与深色主题。

## 8. 提交并创建 PR

- 提交信息和 PR 标题使用英文：主题用简短的祈使句（例如 `Fix the countdown drifting after the tab wakes up`），正文说明原因。API 不兼容的变更在主题前加 `BREAKING (API):`。
- 推送分支并创建指向 `main` 的 PR：

```bash
git push -u origin feat/<short-name>
gh pr create --base main
```

PR 描述应包含：

1. **改了什么、为什么**：问题与改动。
2. **验收标准与结果**：检查过的可观察行为，包括失败路径和受影响的既有行为。
3. **已验证的 head SHA** 以及执行过的检查（`make lint`、`make test`、`make build` 等）。
4. **手动或浏览器验证的观察结果**（如有）。
5. **局限**：未测试的场景及原因。

每个 PR 都会触发 CI，必需检查为 `validate`。合并前若 `main` 有新提交，把它合入你的分支并重跑受影响的检查。发版、Git 标签和 PR 的 `release:*` 标签由维护者处理，贡献者不要创建或推送标签。

## 9. 收尾清理

PR 合并后：

```bash
git switch main
git pull upstream main
git branch -D feat/<short-name>   # PR 以 squash 方式合并，需用 -D
make clean     # 可选：删除 bin/、web/dist 和内嵌产物
```
