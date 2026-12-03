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
```bash
# 使用 Docker Compose 运行（推荐）：
cd docker && docker compose -f docker-compose.yaml up -d
```

```bash
# 也可以使用 Docker 运行：
docker run -d --name webtotp \
  -e ENCRYPTION_KEY=abcdefghijklmnopqrstuvwxyz123456 \
  -e JWT_SECRET=webtotp_secret_key \
  -e JWT_REFRESH_SECRET=webtotp_refresh_secret_key \
  -p 8080:8080 \
  -v $(pwd)/data:/root/.otp \
  ghcr.io/malonzhao/webtotp:latest
```

打开浏览器并访问 http://localhost:8080 即可使用应用。

> 从旧镜像升级（`ghcr.io/malonzhao/webotp`，v1.0.4 之前为 `web-otp`）：先拉取 `ghcr.io/malonzhao/webtotp`，再停止并删除旧容器，然后沿用同一数据目录和原有的 `ENCRYPTION_KEY`、`JWT_SECRET`、`JWT_REFRESH_SECRET` 值启动新镜像。

> 从 v1.1.0 或更早版本升级：v1.1.0 之后的版本以单个 Go 服务器取代 Node.js 服务器和 nginx。无需额外步骤，拉取新镜像后沿用同一数据目录和环境变量启动即可。由 v1.1.0 或更早版本创建的数据库在升级后仍可被 v1.1.0 镜像使用，包括升级后新增的数据，因此可以切换回去。由更新版本首次创建的数据库不能用于 v1.1.0 或更早版本。镜像不含 shell，因此带 shell 的 `docker exec` 和 shell 形式的命令覆盖不可用。

**其他环境变量**
```dotenv
# 用于加密敏感 OTP 数据的 32 字节加密密钥
# 请勿在生产环境使用默认密钥，必须修改并妥善保管
ENCRYPTION_KEY=abcdefghijklmnopqrstuvwxyz123456

# 用于签署 JWT 访问令牌的密钥
# 生产环境必须使用唯一值，长度应为 32+ 个字符
JWT_SECRET=webtotp_secret_key

# 用于签署 JWT 刷新令牌的密钥
# 为确保安全，必须与 JWT_SECRET 不同
JWT_REFRESH_SECRET=webtotp_refresh_secret_key

# 访问令牌的有效期：数字加单位，例如 1800s、30m 或 1h
# 不带单位的数字按毫秒计
JWT_EXPIRES_IN=1800s

# SQLite 数据库文件的位置
DATABASE_URL=file:${HOME}/.otp/otp.db
```

## 🚀 开发

使用 Go 1.27 或更高版本、Node.js 22.x、npm 和 make，在仓库根目录执行以下命令。复制环境文件后，先编辑再继续：将 `DATABASE_URL` 指向可写的本地 SQLite 路径，并按上文说明配置 `ENCRYPTION_KEY`、`JWT_SECRET` 和 `JWT_REFRESH_SECRET`。如果已有 `.env`，请保留，不要覆盖。

```bash
make deps
cp .env.example .env
# 编辑 .env 后，再运行余下的命令。
make dev
```

`make deps` 通过 `npm --prefix web ci` 安装 Web 依赖，并下载 Go 模块。`make dev` 同时启动两个服务：Web 地址为 `http://localhost:5173`，API 地址为 `http://localhost:8080`。请打开 Web 地址，它会把 `/api` 请求转发给 API。首次启动会创建数据库和账号 `admin` / `admin123`。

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
