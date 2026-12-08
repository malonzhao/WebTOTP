# WebTOTP

[English](README.md) | 简体中文

一个用于管理 TOTP（基于时间的一次性密码）的 Web 应用。

- **账号管理**：按认证平台组织和管理账号。
- **用户认证**：支持基于 JWT 的登录认证。
- **屏幕隐私**：验证码和账户名默认遮罩。验证在用户设置中设定的独立二级密码后可显示单张卡片，此后 5 分钟内显示或复制其他卡片无需再次验证；每张显示的卡片 5 分钟后自动恢复遮罩。复制遮罩中的验证码同样需要验证二级密码，复制后卡片保持遮罩。服务器只会把你验证后显示或复制的卡片的验证码和账户名发送到浏览器；如需在传输中保护它们，请通过 HTTPS 访问 WebTOTP。
- **语言切换**：支持英语、简体中文和繁体中文。
- **响应式界面**：适配不同屏幕尺寸，主题跟随系统的浅色或深色设置。

<p align="center">
  <a href="https://github.com/malonzhao/WebTOTP/stargazers"><img src="https://img.shields.io/github/stars/malonzhao/WebTOTP" alt="GitHub Star 数"></a>
  <a href="https://github.com/malonzhao/WebTOTP/forks"><img src="https://img.shields.io/github/forks/malonzhao/WebTOTP" alt="GitHub Fork 数"></a>
  <a href="https://github.com/malonzhao/WebTOTP/issues"><img src="https://img.shields.io/github/issues/malonzhao/WebTOTP" alt="GitHub 开放 Issue 数"></a>
</p>

![应用截图](assets/screenshot.png)

## 🐳 使用方式（Docker 容器）

**快速开始**

推荐在本仓库的 `docker` 目录中使用 Docker Compose 运行。Compose 从 git 忽略的 `docker/.env` 读取密钥，并把数据库保存在命名卷 `webtotp-data` 中：

```bash
cd docker
cp .env.example .env
# 把 .env 中的每个 CHANGE_ME_ 值替换为生成的密钥（见"环境变量"）
docker compose up -d
```

`docker/.env` 缺少 `ENCRYPTION_KEY`、`JWT_SECRET` 或 `JWT_REFRESH_SECRET` 时，Compose 会停止并给出点名该变量的提示；其中任何一个仍是 `CHANGE_ME_` 值时，服务器拒绝创建新数据库，容器会反复重启，`docker logs webtotp` 会点名需要修改的变量。`docker compose down -v` 会删除该卷以及其中存储的所有账号。

也可以使用 Docker 运行，并把数据库保存在挂载到 `/root/.WebTOTP` 的主机目录中：

```bash
docker run -d --name webtotp --restart unless-stopped \
  -e ENCRYPTION_KEY=CHANGE_ME_32_BYTE_ENCRYPTION_KEY \
  -e JWT_SECRET=CHANGE_ME_JWT_SECRET_AT_LEAST_32_BYTES \
  -e JWT_REFRESH_SECRET=CHANGE_ME_JWT_REFRESH_SECRET_AT_LEAST_32_BYTES \
  -p 8080:8080 \
  -v "$(pwd)/data:/root/.WebTOTP" \
  ghcr.io/malonzhao/webtotp:latest
```

首次启动前，请把 `CHANGE_ME_` 值替换为生成的密钥。镜像设置了 `DATABASE_URL=file:/root/.WebTOTP/data.db`，位于挂载目录之内；请不要设置 `DATABASE_URL`，让数据库保持在该目录中。

打开浏览器并访问 http://localhost:8080 即可使用应用。以 `admin` 登录，密码是首次启动前设置的 `ADMIN_PASSWORD`；未设置时使用日志中生成的密码，可用 `docker logs webtotp 2>&1 | grep 'initial administrator password generated'` 查看（见下文 `ADMIN_PASSWORD`）。登录后请立即修改密码。

**把使用 `docker/data` 的 Compose 部署迁移到命名卷**

早期的 `docker/docker-compose.yaml` 直接写有密钥，并挂载 `docker/data`，而 git 跟踪其中的 `otp.db`。更新检出时会替换 `docker/docker-compose.yaml`，并删除被跟踪的 `docker/data/otp.db`；该文件有本地修改时，git 会拒绝更新。因此请在更新之前保存好这两者。在 `docker` 目录中执行：

```bash
# 1. 更新之前：停止服务，记下 ENCRYPTION_KEY、JWT_SECRET 和 JWT_REFRESH_SECRET 的值，
#    并备份数据库（文件属于 root 时用 sudo 复制，再用 sudo chown "$USER" ~/webtotp-data.db.backup
#    把副本交给当前用户）
docker compose down
grep -E 'ENCRYPTION_KEY|JWT_SECRET|JWT_REFRESH_SECRET' docker-compose.yaml
cp data/otp.db ~/webtotp-data.db.backup
# 2. 还原这两个被跟踪的文件，使更新能够替换它们，然后更新
git checkout -- docker-compose.yaml data/otp.db
git pull
# 3. 创建 .env，并把三个变量设为第 1 步记下的值
cp .env.example .env
# 4. 创建容器及其数据卷，把数据库复制进卷，然后启动
docker compose create
docker compose cp ~/webtotp-data.db.backup webtotp:/root/.WebTOTP/data.db
docker compose up -d
```

用原有账号登录，确认验证码与其他验证器一致后，删除 `~/webtotp-data.db.backup`。如果跳过备份，服务会在空卷上启动：服务器要么拒绝 `CHANGE_ME_` 值，要么创建新的管理员。如果记下的值是公开的示例值，之后请按下一条说明更换。

> 从 v1.2.0 或更早版本升级（不兼容变更）：数据库从 `.otp/otp.db` 移到了 `.WebTOTP/data.db`，服务器不再读取旧位置。如果更新后没有移动文件，服务器会在新位置以空数据库启动（并创建新的 `admin`；仍有 `CHANGE_ME_` 值时则拒绝启动）；旧文件保持原样，因此之后仍可按下面的步骤迁移，复制过去的文件会替换新建的空数据库。移动任何文件之前请先停止服务，并在新版本首次启动之前完成数据迁移。
>
> - **Docker Compose**（在 `docker` 目录中）：更新之前，先运行 `docker compose stop webtotp` 和 `docker compose cp webtotp:/root/.otp/otp.db ~/webtotp-data.db.backup`。然后更新检出或拉取新镜像，再运行 `docker compose create --force-recreate` 以新的挂载点重建容器，运行 `docker compose cp ~/webtotp-data.db.backup webtotp:/root/.WebTOTP/data.db`，最后运行 `docker compose up -d`。用原有账号登录，确认验证码与其他验证器一致后，删除 `~/webtotp-data.db.backup`。卷中旧的 `otp.db` 会保留，可以忽略。如果新版本已经在该卷上启动过，请先停止服务，改从 `webtotp:/root/.WebTOTP/otp.db` 复制备份，再用 `docker compose cp` 复制为 `data.db`。
> - **用 `-v` 挂载的主机目录**：停止容器，然后运行 `sudo mv data/otp.db data/data.db`；如果存在 `otp.db-journal`，再运行 `sudo mv data/otp.db-journal data/data.db-journal`（这些文件属于 root 或 UID 65532，因此需要 `sudo`）。把该目录挂载到 `/root/.WebTOTP`（不再是 `/root/.otp`）后启动容器。旧的 `data/otp.db.lock` 可以删除。
> - **可执行文件**：停止服务器，然后运行 `mkdir -m 700 -p ~/.WebTOTP && mv ~/.otp/otp.db ~/.WebTOTP/data.db`；如果存在 `~/.otp/otp.db-journal`，同样把它移到 `~/.WebTOTP/data.db-journal`。
> - **改为继续使用旧位置**：把 `DATABASE_URL` 设为旧路径，在容器中还要同时保留旧挂载点，例如 `-e DATABASE_URL=file:/root/.otp/otp.db` 搭配 `-v "$(pwd)/data:/root/.otp"`。
>
> 迁移后如需切换回 v1.2.0 或更早版本，请停止服务，把 `data.db` 移回旧位置并改回 `otp.db`（容器中重新挂载到 `/root/.otp`）。

> 从 v1.2.0 或更早版本升级：升级后所有用户需要重新登录一次。如果已有部署的 `ENCRYPTION_KEY`、`JWT_SECRET` 或 `JWT_REFRESH_SECRET` 仍是公开的示例值，或 JWT 密钥短于 32 字节，或两个 JWT 密钥相同，服务器仍会启动，但会为每个问题记录一条警告。请把 JWT 密钥换成新生成的值（之后用户需要重新登录），并用 `webtotp rotate-key` 命令更换 `ENCRYPTION_KEY`，该命令会重新加密已存储的密钥（见下文“轮换加密密钥”）；只修改 `ENCRYPTION_KEY` 会导致已存储的密钥无法解密。`JWT_EXPIRES_IN` 超出 60 秒到 30 天的范围时，服务器现在会拒绝启动。对已有数据库，`ADMIN_PASSWORD` 不生效。如果你在本仓库的检出目录中运行 Docker Compose，请先按上文迁移部署；使用 `CHANGE_ME_` 占位值作为 `ENCRYPTION_KEY` 时，服务器无法读取已存储的密钥，`rotate-key` 会报告无法解密的条数且不做任何修改。如果已经更新而没有记下原来的值，`git log -p docker/docker-compose.yaml` 可查到之前的示例值。请把此前使用的 `ENCRYPTION_KEY` 写入 `docker/.env`，在其中设置新的 JWT 密钥，再用 `rotate-key` 更换 `ENCRYPTION_KEY`。

> 从旧镜像升级（`ghcr.io/malonzhao/webotp`，v1.0.4 之前为 `web-otp`）：先拉取 `ghcr.io/malonzhao/webtotp`，再停止并删除旧容器，然后沿用同一数据目录和原有的 `ENCRYPTION_KEY`、`JWT_SECRET`、`JWT_REFRESH_SECRET` 值启动新镜像。

> 从 v1.1.0 或更早版本升级：v1.1.0 之后的版本以单个 Go 服务器取代 Node.js 服务器和 nginx。除按第一条说明移动数据库外无需额外步骤，拉取新镜像后沿用同一数据目录和环境变量启动即可。由 v1.1.0 或更早版本创建的数据库在升级后仍可被 v1.1.0 镜像使用，包括升级后新增的数据，因此按该说明把文件移回后可以切换回去。由更新版本首次创建的数据库不能用于 v1.1.0 或更早版本。镜像不含 shell，因此带 shell 的 `docker exec` 和 shell 形式的命令覆盖不可用。

**容器用户、健康检查与版本**

- **非特权进程**：容器以 root 启动。在打开数据库和端口之前，服务器把数据库目录及其中的 `data.db`、`data.db-journal`、`data.db.lock` 交给 UID 和 GID 65532，然后切换到该用户，且不保留附加组。已有的数据卷和挂载目录无需手动处理。目录中的其他文件保持不变，符号链接不会被跟随。用 `-v` 挂载的主机目录中，这些文件随后在主机上属于 UID 65532。v1.2.0 及更早的镜像以 root 运行，仍能读取这些文件；切换回去只需把数据库移回旧位置并改回旧名（见上文升级说明）。
- **`--user`**：如需自行管理文件属主，用 `--user UID:GID` 启动容器（Compose 中为 `user: "UID:GID"`）。此时服务器以该用户运行，不更改任何属主；无法写入该目录时，进程退出并给出点名数据库路径的提示。请先把目录交给该用户，例如先运行 `sudo chown -R 1000:1000 data`，再运行 `docker run --user 1000:1000 ...`。
- **健康检查**：镜像每 30 秒运行一次 `webtotp healthcheck`。`PORT` 上的服务器在 3 秒内应答发往 `127.0.0.1` 的 API 请求时即为成功；它不检查数据库文件。`docker ps` 会显示状态，服务器就绪后 `docker inspect --format '{{.State.Health.Status}}' webtotp` 输出 `healthy`。
- **版本**：`docker run --rm ghcr.io/malonzhao/webtotp:latest --version` 输出镜像的版本，`server started` 日志条目中的 `version=` 后面也是该版本。
- **固定镜像版本**：`latest` 会随每次发布移动。如需自行决定何时升级，请使用 [Releases](https://github.com/malonzhao/WebTOTP/releases) 中的发布标签，例如 `vX.Y.Z`：使用 Compose 时在 `docker/.env` 中设置 `WEBTOTP_TAG=vX.Y.Z`，使用 `docker run` 时运行 `ghcr.io/malonzhao/webtotp:vX.Y.Z`。

**环境变量**

Docker Compose 从 `docker/.env` 读取这些变量（见 `docker/.env.example`），`docker run` 通过 `-e` 传入，可执行文件从环境变量以及工作目录下的 `.env` 读取。

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `ENCRYPTION_KEY` | 必填 | 用于加密已存储 OTP 密钥的密钥：恰好 32 字节，须妥善保管。 |
| `JWT_SECRET` | 必填 | 用于签署访问令牌的密钥：至少 32 字节。 |
| `JWT_REFRESH_SECRET` | 由 `JWT_SECRET` 派生，并记录警告 | 用于签署刷新令牌的密钥：至少 32 字节，且与 `JWT_SECRET` 不同。 |
| `ADMIN_PASSWORD` | 生成并在日志中记录一次 | `admin` 账号的密码，仅在首次创建数据库时使用：至少 12 个字符。 |
| `JWT_EXPIRES_IN` | `1800s` | 访问令牌的有效期，介于 60s 到 30d 之间：数字加单位，例如 `1800s`、`30m` 或 `1h`。 |
| `TRUSTED_PROXIES` | 空 | 可信反向代理的 IP 地址或 CIDR 范围，以逗号分隔。 |
| `DATABASE_URL` | 主目录下的 `.WebTOTP/data.db`（`HOME`，Windows 上为 `USERPROFILE`）；镜像中为 `file:/root/.WebTOTP/data.db` | SQLite 数据库文件的位置，可带 `file:` 前缀。在容器中请不要设置，或保持在挂载的 `/root/.WebTOTP` 之下。 |
| `PORT` | `8080` | HTTP 服务器的端口，`webtotp healthcheck` 也探测该端口。在容器中请发布同一端口。 |
| `WEB_DIR` | 可执行文件内嵌的 Web 应用 | 改为从该目录提供 Web 应用，作用同 `--web-dir`。在镜像中，该目录须对 UID 65532 可读。 |
| `FRONTEND_URL` | `http://localhost:5173` | 允许跨域访问 API 的来源；仅当 Web 应用由其他来源提供时需要。 |
| `NEW_ENCRYPTION_KEY` | 未设置 | 仅由 `webtotp rotate-key` 读取：用于重新加密已存储密钥的新密钥（见"轮换加密密钥"）。 |
| `WEBTOTP_RUN_AS` | 镜像中为 `65532:65532`；其他环境未设置 | 服务器以 root 启动时切换到的 `UID:GID`（见上文"容器用户"）。只从进程环境读取。设为空值会让服务器继续以 root 运行，不推荐。 |
| `WEBTOTP_TAG` | `latest` | 仅用于 Docker Compose：要运行的镜像标签。 |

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

`webtotp rotate-key` 在一个事务里把全部已存储的密钥从当前的 `ENCRYPTION_KEY` 改为用 `NEW_ENCRYPTION_KEY` 加密，并报告重新加密的条数。它与服务器以相同方式读取这两个密钥和 `DATABASE_URL`：先读环境变量，再读工作目录下的 `.env`。`NEW_ENCRYPTION_KEY` 不是恰好 32 字节、等于公开的示例值或等于 `ENCRYPTION_KEY` 时，命令会拒绝执行。只要有一个已存储的密钥无法用 `ENCRYPTION_KEY` 解密，命令就报告无法解密的条数，且不做任何修改。服务器必须先停止：服务器正在使用数据库时，命令退出并提示先停止服务器；轮换期间启动的服务器会退出并提示数据库正在使用。两者都使用数据库旁的锁文件 `data.db.lock`，请保留该文件。

直接运行可执行文件时，在 `.env` 所在目录执行：

```bash
# 1. 停止服务器，然后备份数据库（此处为默认位置）
cp ~/.WebTOTP/data.db ~/.WebTOTP/data.db.backup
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
# 1. 停止服务器，从已停止的容器中复制出数据库作为备份
docker compose stop webtotp
docker compose cp webtotp:/root/.WebTOTP/data.db ~/webtotp-data.db.backup
# 2. 在当前 shell 中生成新密钥，并记下它供第 4 步使用
export NEW_ENCRYPTION_KEY="$(openssl rand -hex 16)"
echo "$NEW_ENCRYPTION_KEY"
# 3. 在一次性容器中重新加密，该容器沿用服务的 ENCRYPTION_KEY 和数据卷；
#    -e NEW_ENCRYPTION_KEY 从当前 shell 传入新密钥
#    （Docker 需要 sudo 时，用 sudo --preserve-env=NEW_ENCRYPTION_KEY docker compose ... 保留该变量）
docker compose run --rm -e NEW_ENCRYPTION_KEY webtotp rotate-key
unset NEW_ENCRYPTION_KEY
# 4. 把 .env 中的 ENCRYPTION_KEY 改为新密钥，然后重新启动服务器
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

后端从仓库根目录读取 `.env`，`make dev` 运行后端时的工作目录也是仓库根目录。因此相对路径的 `DATABASE_URL` 按仓库根目录解析，从旧目录结构的 `.env` 沿用过来的相对路径现在会指向另一个文件。Web 的可选配置放在 `web/.env`（见 `web/.env.example`），环境变量中设置的值优先于该文件：

- `VITE_API_PROXY_TARGET`：开发服务器转发 `/api` 请求的 API 地址，默认为 `http://localhost:8080`。
- `VITE_DEV_HOST`：开发服务器监听的网卡地址，默认为 `localhost`。设置 `VITE_DEV_HOST=0.0.0.0` 后，局域网中的其他设备可以通过本机 IP 地址打开 Web 地址，例如 `http://192.168.1.10:5173`。

如果 8080 端口已被占用，在 `.env` 中设置 `PORT`，并让开发服务器指向对应的目标地址：在 `web/.env` 中设置 `VITE_API_PROXY_TARGET=http://localhost:8081`，或仅对单次运行使用 `VITE_API_PROXY_TARGET=http://localhost:8081 make dev`。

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

手写的解析器带有 Go fuzz 测试，`go test ./...` 只运行它们的种子语料。要在本地对单个目标做 fuzz，运行下面的命令；Go 一次只能对一个包中的一个目标做 fuzz。发现的失败输入会写入该包的 `testdata/fuzz/`，之后作为 `go test` 的一部分运行。

```bash
go test -run '^$' -fuzz '^FuzzParseDotEnv$' -fuzztime 30s ./internal/config/
```

`make lint` 运行 `go vet`、`gofmt` 检查和 ESLint。

## 🤝 贡献

欢迎贡献！本地环境搭建、分支命名、检查项与 PR 流程请参阅 [CONTRIBUTING.zh-CN.md](CONTRIBUTING.zh-CN.md)。

更新本 README 时，请同步更新英文和简体中文两个版本。

## 📄 许可证

本项目采用 MIT 许可证，详情请参阅 [LICENSE](LICENSE) 文件。
