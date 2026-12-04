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

Before the first start, replace the `CHANGE_ME_` values of `ENCRYPTION_KEY`, `JWT_SECRET`, and `JWT_REFRESH_SECRET` in `docker/docker-compose.yaml`, or in the `docker run` command below, with values generated as described under Environment Variables. The server refuses to create a new database with the example values.

```bash
# Run with Docker Compose (recommended):
cd docker && docker compose -f docker-compose.yaml up -d
```

```bash
# Alternative Run with Docker:
docker run -d --name webtotp \
  -e ENCRYPTION_KEY=CHANGE_ME_32_BYTE_ENCRYPTION_KEY \
  -e JWT_SECRET=CHANGE_ME_JWT_SECRET_AT_LEAST_32_BYTES \
  -e JWT_REFRESH_SECRET=CHANGE_ME_JWT_REFRESH_SECRET_AT_LEAST_32_BYTES \
  -p 8080:8080 \
  -v $(pwd)/data:/root/.otp \
  ghcr.io/malonzhao/webtotp:latest
```

Open a browser and visit http://localhost:8080 to use the application. Sign in as `admin` with the `ADMIN_PASSWORD` you set before the first start, or with the generated password from the log, read with `docker logs webtotp 2>&1 | grep 'initial administrator password generated'` (see `ADMIN_PASSWORD` below). Change the password right after signing in.

> Upgrading from v1.2.0 or earlier: every user signs in again once after the upgrade. A deployment that still uses a published example value for `ENCRYPTION_KEY`, `JWT_SECRET`, or `JWT_REFRESH_SECRET`, or whose JWT secrets are shorter than 32 bytes or equal, keeps starting but logs a warning for each problem. Replace the JWT secrets with generated values (users sign in again afterwards), and replace `ENCRYPTION_KEY` with the `webtotp rotate-key` command, which re-encrypts the stored secrets; changing `ENCRYPTION_KEY` by itself leaves the stored secrets unreadable. A `JWT_EXPIRES_IN` outside 60 seconds to 30 days now stops the server from starting. `ADMIN_PASSWORD` is ignored for an existing database.

> Upgrading from an earlier image (`ghcr.io/malonzhao/webotp`, or `web-otp` before v1.0.4): pull `ghcr.io/malonzhao/webtotp` first, then stop and remove the old container and start the new image with the same data directory and your existing `ENCRYPTION_KEY`, `JWT_SECRET`, and `JWT_REFRESH_SECRET` values.

> Upgrading from v1.1.0 or earlier: releases after v1.1.0 run a single Go server in place of the Node.js server and nginx. No extra steps are needed; pull the new image and start it with the same data directory and variables. A database created by v1.1.0 or earlier stays usable by the v1.1.0 image after the upgrade, including the data added since, so you can switch back. A database first created by a later release cannot be used with v1.1.0 or earlier. The image has no shell, so `docker exec` with a shell and shell command overrides do not work.

**Environment Variables**
```dotenv
# Key for encrypting the stored OTP secrets: exactly 32 bytes, kept secret
ENCRYPTION_KEY=CHANGE_ME_32_BYTE_ENCRYPTION_KEY

# Secret for signing access tokens: at least 32 bytes
JWT_SECRET=CHANGE_ME_JWT_SECRET_AT_LEAST_32_BYTES

# Secret for signing refresh tokens: at least 32 bytes and different from JWT_SECRET
# If unset, a key derived from JWT_SECRET is used and a warning is logged
JWT_REFRESH_SECRET=CHANGE_ME_JWT_REFRESH_SECRET_AT_LEAST_32_BYTES

# Password of the admin account, used only when the database is first created: at least 12 characters
# If unset, a random password is generated and logged once
# ADMIN_PASSWORD=

# Access token lifetime between 60s and 30d: a number with a unit, such as 1800s, 30m, or 1h
# A number without a unit is read as milliseconds, so 1800 is rejected; write 1800s
JWT_EXPIRES_IN=1800s

# Comma-separated IP addresses or CIDR ranges of trusted reverse proxies; empty by default
# TRUSTED_PROXIES=

# Location of the SQLite database file
DATABASE_URL=file:${HOME}/.otp/otp.db
```

Generate the secrets with OpenSSL, running each command separately so the two JWT secrets differ:

```bash
openssl rand -hex 16   # ENCRYPTION_KEY: exactly 32 characters
openssl rand -hex 32   # JWT_SECRET
openssl rand -hex 32   # JWT_REFRESH_SECRET
```

- **Secret checks**: when the server creates a new database, it refuses to start, naming each variable, if `ENCRYPTION_KEY`, `JWT_SECRET`, or `JWT_REFRESH_SECRET` equals a value published in this repository's examples (including the `CHANGE_ME_` placeholders), if a JWT secret is shorter than 32 bytes, or if both JWT secrets are equal. On a database that already holds data, it starts and logs one warning per problem.
- **`JWT_REFRESH_SECRET`**: when unset, refresh tokens are signed with a key derived from `JWT_SECRET`, and a warning is logged at every start. Set it to its own generated value.
- **`ADMIN_PASSWORD`**: the password of the `admin` account, used only when the server initializes a new database, and at least 12 characters. When it is unset, the server generates a random 20-character password and logs it once, in a line containing `msg="initial administrator password generated"`, `username=admin`, and `password=` followed by the password. When running the executable, read it from standard error; with Docker, run `docker logs webtotp`. Change the password right after signing in. On a database that is already initialized, `ADMIN_PASSWORD` is ignored even when set, and no stored password changes.
- **`TRUSTED_PROXIES`**: a comma-separated list of IP addresses or CIDR ranges of reverse proxies. It decides the client address used for login throttling and in logs: `X-Forwarded-For` is honored only for requests from these addresses. The default is empty, which ignores `X-Forwarded-For`. An entry that is not an IP address or CIDR range stops the server from starting. For a reverse proxy that reaches the server over a Docker bridge network, use `172.16.0.0/12`; otherwise use the proxy's own address.
- **`JWT_EXPIRES_IN`**: must be between 60 seconds and 30 days. A number without a unit is read as milliseconds, so `1800` is rejected; write `1800s`.

## 🚀 Development

Use Go 1.27 or later, Node.js 22.x, npm, and make. Run the following commands from the repository root. After copying the environment file, edit it before continuing: point `DATABASE_URL` to a writable local SQLite path, and replace the `CHANGE_ME_` values of `ENCRYPTION_KEY`, `JWT_SECRET`, and `JWT_REFRESH_SECRET` with generated values as described above. Keep an existing `.env` instead of overwriting it.

```bash
make deps
cp .env.example .env
# Edit .env before running the remaining command.
make dev
```

`make deps` installs the web dependencies with `npm --prefix web ci` and downloads the Go modules. `make dev` starts both services: Web at `http://localhost:5173`, API at `http://localhost:8080`. Open the Web address; it forwards `/api` requests to the API. The first start creates the database and the account `admin`. Its password is `ADMIN_PASSWORD` from `.env` when set; otherwise the backend logs a generated password once in the `make dev` output, as described under `ADMIN_PASSWORD` above.

The backend reads `.env` from the repository root, which is its working directory under `make dev`. A relative `DATABASE_URL` therefore resolves against the repository root, so a relative value copied from an `.env` of the previous layout now points to a different file. Optional web settings belong in `web/.env`.

If port 8080 is in use, set `PORT` in `.env` and start with the matching target, for example `VITE_API_PROXY_TARGET=http://localhost:8081 make dev`.

`make build` builds the web app and then `bin/webtotp`, a single executable that serves both the API and the web app.

## 🧪 Testing

```bash
# All tests
make test

# Backend tests (Go)
go test ./...

# Frontend tests
npm --prefix web test
```

`make lint` runs `go vet`, the `gofmt` check, and ESLint.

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
