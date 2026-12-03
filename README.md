# WebTOTP

English | [简体中文](README.zh-CN.md)

A web application for managing TOTP (Time-based One-time Password).

- **Account management**: Organize accounts by authentication platform.
- **User authentication**: Sign in with JWT-based authentication.
- **Language switching**: English, Simplified Chinese, and Traditional Chinese.
- **Responsive interface**: Manage accounts across screen sizes with theme support.

<p align="center">
  <a href="https://github.com/malonzhao/WebTOTP/stargazers"><img src="https://img.shields.io/github/stars/malonzhao/WebTOTP" alt="GitHub stars"></a>
  <a href="https://github.com/malonzhao/WebTOTP/forks"><img src="https://img.shields.io/github/forks/malonzhao/WebTOTP" alt="GitHub forks"></a>
  <a href="https://github.com/malonzhao/WebTOTP/issues"><img src="https://img.shields.io/github/issues/malonzhao/WebTOTP" alt="GitHub open issues"></a>
</p>

![screenshot](assets/screenshot.png)

## 🐳 Usage(Docker Container)

**Quick Start**
```bash
# Run with Docker Compose (recommended):
cd docker && docker compose -f docker-compose.yaml up -d
```

```bash
# Alternative Run with Docker:
docker run -d --name webtotp \
  -e ENCRYPTION_KEY=abcdefghijklmnopqrstuvwxyz123456 \
  -e JWT_SECRET=webtotp_secret_key \
  -e JWT_REFRESH_SECRET=webtotp_refresh_secret_key \
  -p 8080:8080 \
  -v $(pwd)/data:/root/.otp \
  ghcr.io/malonzhao/webtotp:latest
```

Open a browser and visit http://localhost:8080 to use the application.

> Upgrading from an earlier image (`ghcr.io/malonzhao/webotp`, or `web-otp` before v1.0.4): pull `ghcr.io/malonzhao/webtotp` first, then stop and remove the old container and start the new image with the same data directory and your existing `ENCRYPTION_KEY`, `JWT_SECRET`, and `JWT_REFRESH_SECRET` values.

> Upgrading from v1.1.0 or earlier: releases after v1.1.0 run a single Go server in place of the Node.js server and nginx. No extra steps are needed; pull the new image and start it with the same data directory and variables. A database created by v1.1.0 or earlier stays usable by the v1.1.0 image after the upgrade, including the data added since, so you can switch back. A database first created by a later release cannot be used with v1.1.0 or earlier. The image has no shell, so `docker exec` with a shell and shell command overrides do not work.

**Additional Environment Variables**
```dotenv
# 32-byte encryption key for encrypting sensitive OTP data
# DO NOT use default key in production - must be changed and kept secure
ENCRYPTION_KEY=abcdefghijklmnopqrstuvwxyz123456

# Secret key used for signing JWT access tokens
# Unique value required in production - should be 32+ characters
JWT_SECRET=webtotp_secret_key

# Secret key for signing JWT refresh tokens
# Must be different from JWT_SECRET for security
JWT_REFRESH_SECRET=webtotp_refresh_secret_key

# Access token lifetime: a number with a unit, such as 1800s, 30m, or 1h
# A number without a unit is read as milliseconds
JWT_EXPIRES_IN=1800s

# Location of the SQLite database file
DATABASE_URL=file:${HOME}/.otp/otp.db
```

## 🚀 Development

Use Go 1.27 or later, Node.js 22.x, and pnpm 10.21.0. Run the following commands from the repository root. After copying the environment file, edit it before continuing: point `DATABASE_URL` to a writable local SQLite path, and configure `ENCRYPTION_KEY`, `JWT_SECRET`, and `JWT_REFRESH_SECRET` as described above. Keep an existing `.env` instead of overwriting it.

```bash
pnpm install
cp apps/api/.env.example apps/api/.env
# Edit apps/api/.env before running the remaining command.
pnpm dev
```

`pnpm dev` starts both services: Web at `http://localhost:5173`, API at `http://localhost:8080`. Open the Web address; it forwards `/api` requests to the API. The first start creates the database with the account `admin` / `admin123`.

If port 8080 is in use, set `PORT` in `apps/api/.env` and start with the matching target, for example `VITE_API_PROXY_TARGET=http://localhost:8081 pnpm dev`.

`pnpm build` builds the web app and then `apps/api/dist/webtotp`, a single executable that serves both the API and the web app.

## 🧪 Testing

Run tests for specific applications:

```bash
# Backend tests (Go)
pnpm --filter @webtotp/api test

# Frontend tests
pnpm --filter @webtotp/web test
```

## 🤝 Contributing

When updating this README, update both the English and Simplified Chinese editions together.

Contributions are welcome! Please follow these steps:
1. Fork the repository
2. Create your feature branch (`git checkout -b feat/amazing-feature`)
3. Commit your changes (`git commit -m 'feat: Add some AmazingFeature'`)
4. Push to the branch (`git push origin feat/amazing-feature`)
5. Open a Pull Request

## 📄 License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.
