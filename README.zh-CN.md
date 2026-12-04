# WebTOTP

[English](README.md) | 简体中文

一个用于管理 TOTP（基于时间的一次性密码）的 Web 应用。

- **账号管理**：按认证平台组织和管理账号。
- **用户认证**：支持基于 JWT 的登录认证。
- **语言切换**：支持英语、简体中文和繁体中文。
- **响应式界面**：适配不同屏幕尺寸，支持主题切换。

<p align="center">
  <a href="https://github.com/malonzhao/WebTOTP/stargazers"><img src="https://img.shields.io/github/stars/malonzhao/WebTOTP" alt="GitHub Star 数"></a>
  <a href="https://github.com/malonzhao/WebTOTP/forks"><img src="https://img.shields.io/github/forks/malonzhao/WebTOTP" alt="GitHub Fork 数"></a>
  <a href="https://github.com/malonzhao/WebTOTP/issues"><img src="https://img.shields.io/github/issues/malonzhao/WebTOTP" alt="GitHub 开放 Issue 数"></a>
</p>

![应用截图](assets/screenshot.png)

## 🐳 使用方式（Docker 容器）

**快速开始**

首次启动前，请把 `docker/docker-compose.yaml`（或下面 `docker run` 命令）中 `ENCRYPTION_KEY`、`JWT_SECRET`、`JWT_REFRESH_SECRET` 的 `CHANGE_ME_` 值，替换为按"环境变量"一节生成的值。服务器拒绝用示例值创建新数据库。

```bash
# 使用 Docker Compose 运行（推荐）：
cd docker && docker compose -f docker-compose.yaml up -d
```

```bash
# 也可以使用 Docker 运行：
docker run -d --name webtotp \
  -e ENCRYPTION_KEY=CHANGE_ME_32_BYTE_ENCRYPTION_KEY \
  -e JWT_SECRET=CHANGE_ME_JWT_SECRET_AT_LEAST_32_BYTES \
  -e JWT_REFRESH_SECRET=CHANGE_ME_JWT_REFRESH_SECRET_AT_LEAST_32_BYTES \
  -p 8080:8080 \
  -v $(pwd)/data:/root/.otp \
  ghcr.io/malonzhao/webtotp:latest
```

打开浏览器并访问 http://localhost:8080 即可使用应用。以 `admin` 登录，密码是首次启动前设置的 `ADMIN_PASSWORD`；未设置时使用日志中生成的密码，可用 `docker logs webtotp 2>&1 | grep 'initial administrator password generated'` 查看（见下文 `ADMIN_PASSWORD`）。登录后请立即修改密码。

> 从 v1.2.0 或更早版本升级：升级后所有用户需要重新登录一次。如果已有部署的 `ENCRYPTION_KEY`、`JWT_SECRET` 或 `JWT_REFRESH_SECRET` 仍是公开的示例值，或 JWT 密钥短于 32 字节，或两个 JWT 密钥相同，服务器仍会启动，但会为每个问题记录一条警告。请把 JWT 密钥换成新生成的值（之后用户需要重新登录），并用 `webtotp rotate-key` 命令更换 `ENCRYPTION_KEY`，该命令会重新加密已存储的密钥（见下文“轮换加密密钥”）；只修改 `ENCRYPTION_KEY` 会导致已存储的密钥无法解密。`JWT_EXPIRES_IN` 超出 60 秒到 30 天的范围时，服务器现在会拒绝启动。对已有数据库，`ADMIN_PASSWORD` 不生效。如果你在本仓库的检出目录中用示例值运行 Docker Compose，更新检出后 `docker/docker-compose.yaml` 中的这些值会被替换为 `CHANGE_ME_` 占位值；使用占位的 `ENCRYPTION_KEY` 时，服务器无法读取已存储的密钥，`rotate-key` 会报告无法解密的条数且不做任何修改。启动更新后的服务之前，请把此前使用的 `ENCRYPTION_KEY` 填回该文件（`git log -p docker/docker-compose.yaml` 可查到之前的值），并设置新的 JWT 密钥，再用 `rotate-key` 更换 `ENCRYPTION_KEY`。

> 从旧镜像升级（`ghcr.io/malonzhao/webotp`，v1.0.4 之前为 `web-otp`）：先拉取 `ghcr.io/malonzhao/webtotp`，再停止并删除旧容器，然后沿用同一数据目录和原有的 `ENCRYPTION_KEY`、`JWT_SECRET`、`JWT_REFRESH_SECRET` 值启动新镜像。

> 从 v1.1.0 或更早版本升级：v1.1.0 之后的版本以单个 Go 服务器取代 Node.js 服务器和 nginx。无需额外步骤，拉取新镜像后沿用同一数据目录和环境变量启动即可。由 v1.1.0 或更早版本创建的数据库在升级后仍可被 v1.1.0 镜像使用，包括升级后新增的数据，因此可以切换回去。由更新版本首次创建的数据库不能用于 v1.1.0 或更早版本。镜像不含 shell，因此带 shell 的 `docker exec` 和 shell 形式的命令覆盖不可用。

**环境变量**
```dotenv
# 用于加密已存储 OTP 密钥的密钥：恰好 32 字节，须妥善保管
ENCRYPTION_KEY=CHANGE_ME_32_BYTE_ENCRYPTION_KEY

# 用于签署访问令牌的密钥：至少 32 字节
JWT_SECRET=CHANGE_ME_JWT_SECRET_AT_LEAST_32_BYTES

# 用于签署刷新令牌的密钥：至少 32 字节，且与 JWT_SECRET 不同
# 未设置时使用由 JWT_SECRET 派生的密钥，并记录警告
JWT_REFRESH_SECRET=CHANGE_ME_JWT_REFRESH_SECRET_AT_LEAST_32_BYTES

# admin 账号的密码，仅在首次创建数据库时使用：至少 12 个字符
# 未设置时生成随机密码，并在日志中记录一次
# ADMIN_PASSWORD=

# 访问令牌的有效期，介于 60s 到 30d 之间：数字加单位，例如 1800s、30m 或 1h
# 不带单位的数字按毫秒计，因此 1800 会被拒绝，应写成 1800s
JWT_EXPIRES_IN=1800s

# 可信反向代理的 IP 地址或 CIDR 范围，以逗号分隔；默认为空
# TRUSTED_PROXIES=

# SQLite 数据库文件的位置
DATABASE_URL=file:${HOME}/.otp/otp.db
```

用 OpenSSL 生成密钥，每条命令单独运行一次，使两个 JWT 密钥互不相同：

```bash
openssl rand -hex 16   # ENCRYPTION_KEY：恰好 32 个字符
openssl rand -hex 32   # JWT_SECRET
openssl rand -hex 32   # JWT_REFRESH_SECRET
```

- **密钥检查**：服务器创建新数据库时，如果 `ENCRYPTION_KEY`、`JWT_SECRET` 或 `JWT_REFRESH_SECRET` 等于本仓库示例中公开过的值（包括 `CHANGE_ME_` 占位值），或 JWT 密钥短于 32 字节，或两个 JWT 密钥相同，就会拒绝启动并点名每个变量。对已有数据的数据库，服务器会启动，并为每个问题记录一条警告。
- **`JWT_REFRESH_SECRET`**：未设置时，刷新令牌使用由 `JWT_SECRET` 派生的密钥签署，每次启动都会记录警告。请为它单独生成一个值。
- **`ADMIN_PASSWORD`**：`admin` 账号的密码，仅在服务器初始化新数据库时使用，至少 12 个字符。未设置时，服务器生成一个 20 个字符的随机密码，并只在日志中记录一次，该行包含 `msg="initial administrator password generated"`、`username=admin`，以及 `password=` 加上密码。直接运行可执行文件时从标准错误输出查看；使用 Docker 时运行 `docker logs webtotp` 查看。登录后请立即修改密码。如果丢失了生成的密码，而数据库中没有需要保留的账户，可以停止服务器、删除数据库文件后重新启动，最好事先设置 `ADMIN_PASSWORD`；删除该文件会清除所有已存储的账户。对已初始化的数据库，即使设置了 `ADMIN_PASSWORD` 也会被忽略，已存储的密码不会改变。
- **`TRUSTED_PROXIES`**：以逗号分隔的反向代理 IP 地址或 CIDR 范围，决定登录限流和日志中使用的客户端地址：只有来自这些地址的请求才采信 `X-Forwarded-For`。默认为空，即忽略 `X-Forwarded-For`。其中某项不是 IP 地址或 CIDR 范围时，服务器会拒绝启动。只列出代理本身：写代理自身的地址；代理是容器时，写为它分配的固定地址。只有在服务器端口没有对外发布时，才可以列出网段，例如某个 Docker 网络的网段：在某些 Docker 环境中，直接连到已发布端口的请求来自该网段内的网关，从而可以用 `X-Forwarded-For` 自选客户端地址。
- **`JWT_EXPIRES_IN`**：必须介于 60 秒到 30 天之间。不带单位的数字按毫秒计，因此 `1800` 会被拒绝，应写成 `1800s`。

**轮换加密密钥**

`webtotp rotate-key` 在一个事务里把全部已存储的密钥从当前的 `ENCRYPTION_KEY` 改为用 `NEW_ENCRYPTION_KEY` 加密，并报告重新加密的条数。它与服务器以相同方式读取这两个密钥和 `DATABASE_URL`：先读环境变量，再读工作目录下的 `.env`。`NEW_ENCRYPTION_KEY` 不是恰好 32 字节、等于公开的示例值或等于 `ENCRYPTION_KEY` 时，命令会拒绝执行。只要有一个已存储的密钥无法用 `ENCRYPTION_KEY` 解密，命令就报告无法解密的条数，且不做任何修改。服务器必须先停止：服务器正在使用数据库时，命令退出并提示先停止服务器；轮换期间启动的服务器会退出并提示数据库正在使用。两者都使用数据库旁的锁文件 `otp.db.lock`，请保留该文件。

直接运行可执行文件时，在 `.env` 所在目录执行：

```bash
# 1. 停止服务器，然后备份数据库（此处为默认位置）
cp ~/.otp/otp.db ~/.otp/otp.db.backup
# 2. 在当前 shell 中生成新密钥，并记下它供第 4 步使用
export NEW_ENCRYPTION_KEY="$(openssl rand -hex 16)"
echo "$NEW_ENCRYPTION_KEY"
# 3. 重新加密；此时 ENCRYPTION_KEY 仍是当前密钥
./webtotp rotate-key
# 4. 把 .env 中的 ENCRYPTION_KEY 改为新密钥，然后重新启动服务器
unset NEW_ENCRYPTION_KEY
./webtotp
```

使用 Docker Compose 时，在 `docker` 目录执行：

```bash
# 1. 停止服务器并备份数据库（数据目录属于 root 时加 sudo）
docker compose stop webtotp
cp data/otp.db data/otp.db.backup
# 2. 在当前 shell 中生成新密钥，并记下它供第 4 步使用
export NEW_ENCRYPTION_KEY="$(openssl rand -hex 16)"
echo "$NEW_ENCRYPTION_KEY"
# 3. 在一次性容器中重新加密，该容器沿用服务的 ENCRYPTION_KEY 和数据卷；
#    -e NEW_ENCRYPTION_KEY 从当前 shell 传入新密钥
#    （Docker 需要 sudo 时，用 sudo --preserve-env=NEW_ENCRYPTION_KEY docker compose ... 保留该变量）
docker compose run --rm -e NEW_ENCRYPTION_KEY webtotp rotate-key
unset NEW_ENCRYPTION_KEY
# 4. 把 docker-compose.yaml 中的 ENCRYPTION_KEY 改为新密钥，然后重新启动服务器
docker compose up -d
```

成功时日志中有一行包含 `msg="encryption key rotated"`，以及 `reencrypted=` 加上条数。重启后确认显示的验证码与其他验证器一致，然后删除备份，因为备份仍可用旧密钥解密。

## 🚀 开发

使用 Go 1.27 或更高版本、Node.js 22.x、npm 和 make，在仓库根目录执行以下命令。复制环境文件后，先编辑再继续：将 `DATABASE_URL` 指向可写的本地 SQLite 路径，并按上文说明把 `ENCRYPTION_KEY`、`JWT_SECRET` 和 `JWT_REFRESH_SECRET` 的 `CHANGE_ME_` 值替换为生成的值。如果已有 `.env`，请保留，不要覆盖。

```bash
make deps
cp .env.example .env
# 编辑 .env 后，再运行余下的命令。
make dev
```

`make deps` 通过 `npm --prefix web ci` 安装 Web 依赖，并下载 Go 模块。`make dev` 同时启动两个服务：Web 地址为 `http://localhost:5173`，API 地址为 `http://localhost:8080`。请打开 Web 地址，它会把 `/api` 请求转发给 API。首次启动会创建数据库和账号 `admin`。设置了 `.env` 中的 `ADMIN_PASSWORD` 时以它为密码；否则后端会在 `make dev` 的输出中记录一次生成的密码，详见上文 `ADMIN_PASSWORD`。

后端从仓库根目录读取 `.env`，`make dev` 运行后端时的工作目录也是仓库根目录。因此相对路径的 `DATABASE_URL` 按仓库根目录解析，从旧目录结构的 `.env` 沿用过来的相对路径现在会指向另一个文件。Web 的可选配置放在 `web/.env`。

如果 8080 端口已被占用，在 `.env` 中设置 `PORT`，并用对应的目标地址启动，例如 `VITE_API_PROXY_TARGET=http://localhost:8081 make dev`。

`make build` 先构建 Web 应用，再生成 `bin/webtotp`，这是同时提供 API 和 Web 应用的单个可执行文件。

## 🧪 测试

```bash
# 全部测试
make test

# 后端测试（Go）
go test ./...

# 前端测试
npm --prefix web test
```

`make lint` 运行 `go vet`、`gofmt` 检查和 ESLint。

## 🤝 贡献

更新本 README 时，请同步更新英文和简体中文两个版本。

欢迎贡献！请按以下步骤操作：
1. Fork 本仓库
2. 创建功能分支（`git checkout -b feat/amazing-feature`）
3. 提交更改（`git commit -m 'feat: Add some AmazingFeature'`）
4. 推送到分支（`git push origin feat/amazing-feature`）
5. 发起 Pull Request

## 📄 许可证

本项目采用 MIT 许可证，详情请参阅 [LICENSE](LICENSE) 文件。
