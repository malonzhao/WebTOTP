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

# Access token expiration time in seconds
# 3600s = 1 hour, adjust based on security requirements
JWT_EXPIRES_IN=1800s

# Database connection string in Prisma format for sqlite
DATABASE_URL=file:${HOME}/.otp/otp.db
```

## 🚀 Development

Use Node.js 22.x and pnpm 10.21.0. Run the following commands from the repository root. After copying the environment file, edit it before continuing: set `NODE_ENV=development`, point `DATABASE_URL` to a writable local SQLite path, and configure `ENCRYPTION_KEY`, `JWT_SECRET`, and `JWT_REFRESH_SECRET` as described above. Keep an existing `.env` instead of overwriting it.

```bash
pnpm install
cp apps/api/.env.example apps/api/.env
# Edit apps/api/.env before running the remaining commands.
pnpm -F @webtotp/api prisma:generate
pnpm -F @webtotp/api db:migrate
pnpm -F @webtotp/api db:seed
pnpm dev
```

`pnpm dev` starts both services: Web at `http://localhost:5173`, API at `http://localhost:3000`. The seed creates the account `admin` / `admin123`.

## 🧪 Testing

Run tests for specific applications:

```bash
# Backend tests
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
