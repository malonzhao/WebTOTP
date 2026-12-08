# WebTOTP

English | [简体中文](README.zh-CN.md)

A web application for managing TOTP (Time-based One-time Password).

- **Account management**: Organize accounts by authentication platform.
- **User authentication**: Sign in with JWT-based authentication.
- **Screen privacy**: Codes and account names are masked by default. Each card can be shown after you verify a separate secondary password, set in User settings, and other cards can then be shown or copied without asking again for 5 minutes; each shown card masks itself again after 5 minutes. Copying a masked code asks for the secondary password the same way, and the card stays masked. The server sends a code or account name to the browser only for a card you show or copy after verifying; serve WebTOTP over HTTPS to protect them in transit.
- **Language switching**: English, Simplified Chinese, and Traditional Chinese.
- **Responsive interface**: Manage accounts across screen sizes with a theme that follows the system's light or dark setting.

<p align="center">
  <a href="https://github.com/malonzhao/WebTOTP/stargazers"><img src="https://img.shields.io/github/stars/malonzhao/WebTOTP" alt="GitHub stars"></a>
  <a href="https://github.com/malonzhao/WebTOTP/forks"><img src="https://img.shields.io/github/forks/malonzhao/WebTOTP" alt="GitHub forks"></a>
  <a href="https://github.com/malonzhao/WebTOTP/issues"><img src="https://img.shields.io/github/issues/malonzhao/WebTOTP" alt="GitHub open issues"></a>
</p>

![screenshot](assets/screenshot.png)

## 🐳 Usage(Docker Container)

**Quick Start**

Run with Docker Compose (recommended) from the `docker` directory of this repository. Compose reads the secrets from `docker/.env`, which git ignores, and keeps the database in the named volume `webtotp-data`:

```bash
cd docker
cp .env.example .env
# Replace each CHANGE_ME_ value in .env with a generated secret (see Environment Variables)
docker compose up -d
```

Compose stops with a message naming the variable when `ENCRYPTION_KEY`, `JWT_SECRET`, or `JWT_REFRESH_SECRET` is missing from `docker/.env`, and the server refuses to create a new database while any of them still holds its `CHANGE_ME_` value; the container then keeps restarting, and `docker logs webtotp` names the variables to change. `docker compose down -v` deletes the volume together with every stored account.

Alternatively, run with Docker and keep the database in a host directory mounted at `/root/.WebTOTP`:

```bash
docker run -d --name webtotp --restart unless-stopped \
  -e ENCRYPTION_KEY=CHANGE_ME_32_BYTE_ENCRYPTION_KEY \
  -e JWT_SECRET=CHANGE_ME_JWT_SECRET_AT_LEAST_32_BYTES \
  -e JWT_REFRESH_SECRET=CHANGE_ME_JWT_REFRESH_SECRET_AT_LEAST_32_BYTES \
  -p 8080:8080 \
  -v "$(pwd)/data:/root/.WebTOTP" \
  ghcr.io/malonzhao/webtotp:latest
```

Replace the `CHANGE_ME_` values with generated secrets before the first start. The image sets `DATABASE_URL=file:/root/.WebTOTP/data.db`, inside the mounted directory; leave `DATABASE_URL` unset so the database stays there.

Open a browser and visit http://localhost:8080 to use the application. Sign in as `admin` with the `ADMIN_PASSWORD` you set before the first start, or with the generated password from the log, read with `docker logs webtotp 2>&1 | grep 'initial administrator password generated'` (see `ADMIN_PASSWORD` below). Change the password right after signing in.

**Moving a Compose setup from `docker/data` to the named volume**

Earlier versions of `docker/docker-compose.yaml` held the secrets and mounted `docker/data`, where git tracked `otp.db`. Updating the checkout replaces `docker/docker-compose.yaml` and deletes the tracked `docker/data/otp.db`, or refuses to update while that file has local changes. Save both before you update. From the `docker` directory:

```bash
# 1. Before updating: stop the service, note the values of ENCRYPTION_KEY, JWT_SECRET, and
#    JWT_REFRESH_SECRET, and back up the database (if the file belongs to root, copy it
#    with sudo, then give the copy to your user with sudo chown "$USER" ~/webtotp-data.db.backup)
docker compose down
grep -E 'ENCRYPTION_KEY|JWT_SECRET|JWT_REFRESH_SECRET' docker-compose.yaml
cp data/otp.db ~/webtotp-data.db.backup
# 2. Restore both tracked files so that the update can replace them, then update
git checkout -- docker-compose.yaml data/otp.db
git pull
# 3. Create .env and set the three variables to the values noted in step 1
cp .env.example .env
# 4. Create the container and its volume, copy the database into the volume, and start
docker compose create
docker compose cp ~/webtotp-data.db.backup webtotp:/root/.WebTOTP/data.db
docker compose up -d
```

Sign in with your existing account, check that the codes match your other authenticator, then delete `~/webtotp-data.db.backup`. Without the backup, the service starts on an empty volume: the server refuses the `CHANGE_ME_` values or creates a new administrator. If the noted values are published example values, replace them afterwards as the next note describes.

> Upgrading from v1.2.0 or earlier (breaking change): the database moved from `.otp/otp.db` to `.WebTOTP/data.db`, and the server no longer reads the old location. If you update without moving the file, the server starts with an empty database at the new location (and a new `admin`, or it refuses to start while `CHANGE_ME_` values remain); the old file stays untouched, so you can still follow the steps below afterwards, and the copy replaces the new empty database. Stop the service before you move anything, and move the data before the first start of the new version.
>
> - **Docker Compose** (from the `docker` directory): before updating, run `docker compose stop webtotp` and `docker compose cp webtotp:/root/.otp/otp.db ~/webtotp-data.db.backup`. Then update the checkout or pull the new image, and run `docker compose create --force-recreate` to rebuild the container with the new mount point, `docker compose cp ~/webtotp-data.db.backup webtotp:/root/.WebTOTP/data.db`, and `docker compose up -d`. Sign in with your existing account, check that the codes match your other authenticator, then delete `~/webtotp-data.db.backup`. The old `otp.db` stays in the volume and can be ignored. If the new version already started on the volume, stop it and copy the backup from `webtotp:/root/.WebTOTP/otp.db` instead, then continue with `docker compose cp` into `data.db`.
> - **Host directory mounted with `-v`**: stop the container, then run `sudo mv data/otp.db data/data.db`, and `sudo mv data/otp.db-journal data/data.db-journal` if that file exists (the files belong to root or to UID 65532, so `sudo` is needed). Mount the directory at `/root/.WebTOTP` instead of `/root/.otp` and start the container. The old `data/otp.db.lock` can be deleted.
> - **Executable**: stop the server, then run `mkdir -m 700 -p ~/.WebTOTP && mv ~/.otp/otp.db ~/.WebTOTP/data.db`, and move `~/.otp/otp.db-journal` to `~/.WebTOTP/data.db-journal` the same way if it exists.
> - **Keep the old location instead**: set `DATABASE_URL` to the old path, and in a container keep the old mount point as well, for example `-e DATABASE_URL=file:/root/.otp/otp.db` with `-v "$(pwd)/data:/root/.otp"`.
>
> To switch back to v1.2.0 or earlier after the move, stop the service and move `data.db` back to `otp.db` at the old location (in a container, mounted at `/root/.otp` again).

> Upgrading from v1.2.0 or earlier: every user signs in again once after the upgrade. A deployment that still uses a published example value for `ENCRYPTION_KEY`, `JWT_SECRET`, or `JWT_REFRESH_SECRET`, or whose JWT secrets are shorter than 32 bytes or equal, keeps starting but logs a warning for each problem. Replace the JWT secrets with generated values (users sign in again afterwards), and replace `ENCRYPTION_KEY` with the `webtotp rotate-key` command, which re-encrypts the stored secrets (see Rotating the encryption key below); changing `ENCRYPTION_KEY` by itself leaves the stored secrets unreadable. A `JWT_EXPIRES_IN` outside 60 seconds to 30 days now stops the server from starting. `ADMIN_PASSWORD` is ignored for an existing database. If you run Docker Compose from a checkout of this repository, move the setup as described above first; with a `CHANGE_ME_` placeholder as `ENCRYPTION_KEY`, the server cannot read the stored secrets, and `rotate-key` reports how many stored secrets it cannot decrypt and changes nothing. If you already updated without noting the values, `git log -p docker/docker-compose.yaml` shows the earlier example values. Put the `ENCRYPTION_KEY` you used before into `docker/.env`, set new JWT secrets there, then replace `ENCRYPTION_KEY` with `rotate-key`.

> Upgrading from an earlier image (`ghcr.io/malonzhao/webotp`, or `web-otp` before v1.0.4): pull `ghcr.io/malonzhao/webtotp` first, then stop and remove the old container and start the new image with the same data directory and your existing `ENCRYPTION_KEY`, `JWT_SECRET`, and `JWT_REFRESH_SECRET` values.

> Upgrading from v1.1.0 or earlier: releases after v1.1.0 run a single Go server in place of the Node.js server and nginx. Apart from moving the database as the first note describes, no extra steps are needed; pull the new image and start it with the same data directory and variables. A database created by v1.1.0 or earlier stays usable by the v1.1.0 image after the upgrade, including the data added since, so you can switch back after moving the file back as that note describes. A database first created by a later release cannot be used with v1.1.0 or earlier. The image has no shell, so `docker exec` with a shell and shell command overrides do not work.

**Container user, health check, and version**

- **Unprivileged process**: the container starts as root. Before it opens the database or the port, the server gives the database directory and the files `data.db`, `data.db-journal`, and `data.db.lock` in it to UID and GID 65532, then switches to that user with no supplementary groups. Existing volumes and mounted directories need no manual step. Other files in the directory are left unchanged, and symbolic links are not followed. In a host directory mounted with `-v`, these files then belong to UID 65532 on the host. Images up to v1.2.0 run as root and can still read them; switching back only needs the database moved back to its old name and location (see the upgrade notes above).
- **`--user`**: to manage ownership yourself, start the container with `--user UID:GID` (`user: "UID:GID"` in Compose). The server then runs as that user, changes no ownership, and exits with a message naming the database path when it cannot write to the directory. Give the directory to that user first, for example with `sudo chown -R 1000:1000 data` before `docker run --user 1000:1000 ...`.
- **Health check**: the image runs `webtotp healthcheck` every 30 seconds. It succeeds when the server on `PORT` answers an API request on `127.0.0.1` within 3 seconds; it does not check the database file. `docker ps` shows the state, and `docker inspect --format '{{.State.Health.Status}}' webtotp` prints `healthy` once the server is up.
- **Version**: `docker run --rm ghcr.io/malonzhao/webtotp:latest --version` prints the version of an image, and the `server started` log entry contains `version=` followed by it.
- **Pinning the image**: `latest` moves to every new release. To upgrade when you choose, use a release tag such as `vX.Y.Z` from the [releases](https://github.com/malonzhao/WebTOTP/releases): set `WEBTOTP_TAG=vX.Y.Z` in `docker/.env` for Compose, or run `ghcr.io/malonzhao/webtotp:vX.Y.Z` with `docker run`.

**Environment Variables**

Docker Compose reads these variables from `docker/.env` (see `docker/.env.example`), `docker run` takes them with `-e`, and the executable reads them from the environment and from `.env` in its working directory.

| Variable | Default | Description |
| --- | --- | --- |
| `ENCRYPTION_KEY` | Required | Key for encrypting the stored OTP secrets: exactly 32 bytes, kept secret. |
| `JWT_SECRET` | Required | Secret for signing access tokens: at least 32 bytes. |
| `JWT_REFRESH_SECRET` | Derived from `JWT_SECRET`, with a warning | Secret for signing refresh tokens: at least 32 bytes and different from `JWT_SECRET`. |
| `ADMIN_PASSWORD` | Generated and logged once | Password of the `admin` account, used only when the database is first created: at least 12 characters. |
| `JWT_EXPIRES_IN` | `1800s` | Access token lifetime between 60s and 30d: a number with a unit, such as `1800s`, `30m`, or `1h`. |
| `TRUSTED_PROXIES` | Empty | Comma-separated IP addresses or CIDR ranges of trusted reverse proxies. |
| `DATABASE_URL` | `.WebTOTP/data.db` in the home directory (`HOME`, or `USERPROFILE` on Windows); `file:/root/.WebTOTP/data.db` in the image | Location of the SQLite database file, with an optional `file:` prefix. In a container, leave it unset or keep it under the mounted `/root/.WebTOTP`. |
| `PORT` | `8080` | Port of the HTTP server, also probed by `webtotp healthcheck`. In a container, publish the same port. |
| `WEB_DIR` | The web app embedded in the executable | Serve the web app from this directory instead, like `--web-dir`. In the image, the directory must be readable by UID 65532. |
| `FRONTEND_URL` | `http://localhost:5173` | Origin allowed to make cross-origin requests to the API; needed only when the web app is served from another origin. |
| `NEW_ENCRYPTION_KEY` | Unset | Read only by `webtotp rotate-key`: the key to re-encrypt the stored secrets with (see Rotating the encryption key). |
| `WEBTOTP_RUN_AS` | `65532:65532` in the image; unset elsewhere | `UID:GID` that the server switches to when it starts as root (see Container user above). Read from the process environment only. An empty value keeps the server running as root, which is not recommended. |
| `WEBTOTP_TAG` | `latest` | Docker Compose only: the image tag to run. |

Generate the secrets with OpenSSL, running each command separately so the two JWT secrets differ:

```bash
openssl rand -hex 16   # ENCRYPTION_KEY: exactly 32 characters
openssl rand -hex 32   # JWT_SECRET
openssl rand -hex 32   # JWT_REFRESH_SECRET
```

- **Secret checks**: when the server creates a new database, it refuses to start, naming each variable, if `ENCRYPTION_KEY`, `JWT_SECRET`, or `JWT_REFRESH_SECRET` equals a value published in this repository's examples (including the `CHANGE_ME_` placeholders), if a JWT secret is shorter than 32 bytes, or if both JWT secrets are equal. On a database that already holds data, it starts and logs one warning per problem.
- **`JWT_REFRESH_SECRET`**: when unset, refresh tokens are signed with a key derived from `JWT_SECRET`, and a warning is logged at every start. Set it to its own generated value.
- **`ADMIN_PASSWORD`**: the password of the `admin` account, used only when the server initializes a new database, and at least 12 characters. When it is unset, the server generates a random 20-character password and logs it once, in a line containing `msg="initial administrator password generated"`, `username=admin`, and `password=` followed by the password. When running the executable, read it from standard error; with Docker, run `docker logs webtotp`. Change the password right after signing in. If the generated password is lost while the database holds no accounts you want to keep, stop the server, delete the database file, and start it again, preferably with `ADMIN_PASSWORD` set; deleting the file removes every stored account. On a database that is already initialized, `ADMIN_PASSWORD` is ignored even when set, and no stored password changes.
- **`TRUSTED_PROXIES`**: a comma-separated list of IP addresses or CIDR ranges of reverse proxies. It decides the client address used for login throttling and in logs: `X-Forwarded-For` is honored only for requests from these addresses. The default is empty, which ignores `X-Forwarded-For`. An entry that is not an IP address or CIDR range stops the server from starting. List only the proxy: its own address, or for a proxy container a fixed address assigned to it. List a network range, such as the subnet of a Docker network, only when the server's port is not published: on some Docker setups, direct connections to a published port arrive from the network's gateway inside that range and could then choose their client address with `X-Forwarded-For`.
- **`JWT_EXPIRES_IN`**: must be between 60 seconds and 30 days. A number without a unit is read as milliseconds, so `1800` is rejected; write `1800s`.

**Rotating the encryption key**

`webtotp rotate-key` re-encrypts every stored secret from the current `ENCRYPTION_KEY` to `NEW_ENCRYPTION_KEY` in one transaction and reports how many it re-encrypted. It reads both keys and `DATABASE_URL` the way the server does, from the environment and from `.env` in the working directory. It refuses a `NEW_ENCRYPTION_KEY` that is not exactly 32 bytes, that equals a published example value, or that equals `ENCRYPTION_KEY`. If any stored secret does not decrypt with `ENCRYPTION_KEY`, it reports how many and changes nothing. The server must be stopped: while a server uses the database, the command exits with a message to stop it first, and a server started during a rotation exits with a message that the database is in use. Both hold the lock file `data.db.lock` next to the database; leave it in place.

With the executable, from the directory that holds your `.env`:

```bash
# 1. Stop the server, then back up the database (here the default location)
cp ~/.WebTOTP/data.db ~/.WebTOTP/data.db.backup
# 2. Generate the new key in this shell and note it for step 4
export NEW_ENCRYPTION_KEY="$(openssl rand -hex 16)"
echo "$NEW_ENCRYPTION_KEY"
# 3. Re-encrypt; ENCRYPTION_KEY still holds the current key
./webtotp rotate-key
# 4. In .env, set ENCRYPTION_KEY to the new key, then start the server again
unset NEW_ENCRYPTION_KEY
./webtotp
```

With Docker Compose, from the `docker` directory:

```bash
# 1. Stop the server and copy the database out of the stopped container as a backup
docker compose stop webtotp
docker compose cp webtotp:/root/.WebTOTP/data.db ~/webtotp-data.db.backup
# 2. Generate the new key in this shell and note it for step 4
export NEW_ENCRYPTION_KEY="$(openssl rand -hex 16)"
echo "$NEW_ENCRYPTION_KEY"
# 3. Re-encrypt in a one-off container that uses the service's ENCRYPTION_KEY and data volume;
#    -e NEW_ENCRYPTION_KEY passes the value from this shell
#    (when Docker needs sudo, keep the variable with sudo --preserve-env=NEW_ENCRYPTION_KEY docker compose ...)
docker compose run --rm -e NEW_ENCRYPTION_KEY webtotp rotate-key
unset NEW_ENCRYPTION_KEY
# 4. In .env, set ENCRYPTION_KEY to the new key, then start the server again
docker compose up -d
```

A successful run logs a line containing `msg="encryption key rotated"` and `reencrypted=` followed by the count. Check that the codes shown after the restart match your other authenticator, then delete the backup, since it can still be read with the old key.

## 🚀 Development

Use Go 1.27 or later, Node.js 22.x, npm, and make. Run the following commands from the repository root. After copying the environment file, edit it before continuing: point `DATABASE_URL` to a writable local SQLite path, and replace the `CHANGE_ME_` values of `ENCRYPTION_KEY`, `JWT_SECRET`, and `JWT_REFRESH_SECRET` with generated values as described above. Keep an existing `.env` instead of overwriting it.

```bash
make deps
cp .env.example .env
# Edit .env before running the remaining command.
make dev
```

`make deps` installs the web dependencies with `npm --prefix web ci` and downloads the Go modules. `make dev` starts both services: Web at `http://localhost:5173`, API at `http://localhost:8080`. Open the Web address; it forwards `/api` requests to the API. The first start creates the database and the account `admin`. Its password is `ADMIN_PASSWORD` from `.env` when set; otherwise the backend logs a generated password once in the `make dev` output, as described under `ADMIN_PASSWORD` above.

The backend reads `.env` from the repository root, which is its working directory under `make dev`. A relative `DATABASE_URL` therefore resolves against the repository root, so a relative value copied from an `.env` of the previous layout now points to a different file. Optional web settings belong in `web/.env` (see `web/.env.example`); variables set in the environment take precedence over that file:

- `VITE_API_PROXY_TARGET`: the API address that the dev server forwards `/api` requests to, `http://localhost:8080` by default.
- `VITE_DEV_HOST`: the interface the dev server listens on, `localhost` by default. Set `VITE_DEV_HOST=0.0.0.0` to open the Web address from another device on your network by this machine's IP address, for example `http://192.168.1.10:5173`.

If port 8080 is in use, set `PORT` in `.env` and point the dev server at the matching target, either with `VITE_API_PROXY_TARGET=http://localhost:8081` in `web/.env` or for a single run with `VITE_API_PROXY_TARGET=http://localhost:8081 make dev`.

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

The hand-written parsers have Go fuzz tests. `go test ./...` runs only their seed corpora. To fuzz one target locally, run the following command; Go fuzzes one target of one package at a time. A failing input is written to `testdata/fuzz/` in that package and then runs as part of `go test`.

```bash
go test -run '^$' -fuzz '^FuzzParseDotEnv$' -fuzztime 30s ./internal/config/
```

`make lint` runs `go vet`, the `gofmt` check, and ESLint.

## 🤝 Contributing

Contributions are welcome! See [CONTRIBUTING.md](CONTRIBUTING.md) for the local setup, branch naming, checks, and pull request steps.

When updating this README, update both the English and Simplified Chinese editions together.

## 📄 License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.
