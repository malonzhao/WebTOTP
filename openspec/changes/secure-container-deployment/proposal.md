## Why

The recommended deployment path puts user data at risk. `docker/docker-compose.yaml` bind-mounts `docker/data`, and `docker/data/otp.db` is tracked by git; it already holds a test user and binding, and commit `6112fb7` committed a run-modified copy. Anyone who runs Compose from a clone writes their real TOTP secrets into a tracked file that `git add -A` will commit. The image also runs as root, has no health check, cannot report its version, and README's Docker examples contain a `DATABASE_URL=file:${HOME}/...` line that places the database outside the mounted volume.

The tracked database also defeats the first-start protection of `harden-authentication-and-secrets`. It holds an `admin` account whose password is `admin123`, so a server started on it treats the installation as existing: it only warns about the published `CHANGE_ME_` secrets, ignores `ADMIN_PASSWORD`, and generates no password. Anyone can then sign in as `admin`/`admin123`, and with unchanged example JWT secrets anyone can forge tokens. README's statement that the server refuses to create a new database with the example values does not hold for the recommended Compose path. This change is planned to merge before the next release.

## What Changes

- Stop tracking `docker/data/otp.db` and ignore `docker/data/`, database files outside `testdata/`, and `.env.*` variants; `docker/.env` is already ignored.
- **BREAKING (Compose)**: `docker/docker-compose.yaml` stores data in a named volume instead of `./data`, reads secrets from `docker/.env` (with a tracked `docker/.env.example`), fails fast when a required variable is missing, restarts unless stopped, and lets the image tag be chosen with `WEBTOTP_TAG`. `docker/.env.example` uses the `CHANGE_ME_` placeholders, which the server refuses on a new database. README gives migration steps for existing Compose users: before pulling, stop the service, copy the three secret values out of the local Compose file, and back up `docker/data/otp.db`, because the pull deletes or refuses to replace both files; then copy the backup into the new volume.
- The container still starts as root so existing volumes keep working, but the server changes the data directory's ownership to a built-in unprivileged user (UID/GID 65532) and drops privileges before opening the database or the port. A container started with `--user` skips this step.
- New `webtotp healthcheck` command, used as the image `HEALTHCHECK`.
- New `webtotp --version`. Images and `make build` embed the version from the root `VERSION` file, and the startup log reports it.
- README (both languages): the Compose quick start with `docker/.env` and the migration; the rotate-key steps and the v1.2.0 upgrade note rewritten for the named volume; `PORT`, `WEB_DIR`, `FRONTEND_URL`, `NEW_ENCRYPTION_KEY`, `WEBTOTP_TAG`, and `WEBTOTP_RUN_AS` added to the variable table; the `${HOME}` example corrected; image pinning advice, `--user`, and the health check. Secret generation, the first administrator password, `ADMIN_PASSWORD`, `TRUSTED_PROXIES`, and `JWT_EXPIRES_IN` are already documented since PR #17.

## Non-goals

- Secret validation, the administrator password, and `rotate-key` were delivered by `harden-authentication-and-secrets` (PR #17). This change only documents them for container users.
- Pinning base images and actions by digest, and multi-architecture CI, belong to `harden-release-pipeline`.
- A new HTTP health route. The health check probes the existing server.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `server-runtime`: the container interface (non-root process with automatic ownership repair, health check, version reporting); new `healthcheck` and `--version` commands; the weak-secret scenarios refer to `docker/.env.example` instead of the Compose file.

## Impact

- **Repository**: `docker/data/otp.db` removed, `.gitignore` extended, new `docker/.env.example`. `.dockerignore` already excludes `docker`, `data`, `testdata`, and `.env` files and does not change.
- **Code**: `cmd/webtotp` (privilege drop, `healthcheck`, `--version`, version in the startup log, usage text and `TestHelpListsBothUsages`), Linux-only system calls behind build tags.
- **Image**: `docker/Dockerfile` prepares `/root/.otp` for UID 65532, adds `HEALTHCHECK`, and takes a `VERSION` build argument; `build-images.yml` and the CI image job pass it.
- **Users**: Compose users follow a one-time migration of their database into the named volume. `docker run` users with `-v <dir>:/root/.otp` need no change; ownership is fixed automatically.
- **Depends on**: `harden-authentication-and-secrets` (the documented secret rules, `ADMIN_PASSWORD`, and `rotate-key`), merged in PR #17.
- **Order**: first of the planned changes (secure-container → harden-release-pipeline → align-specs-and-backend-maintenance → validate-secrets-and-protect-platforms → fix-web-session-and-code-refresh → modernize-web-tooling-and-structure → improve-web-feedback-i18n-and-accessibility). `harden-release-pipeline` follows and edits the same `docker/Dockerfile`, CI image job, and `build-images.yml`. `align-specs-and-backend-maintenance` also edits `cmd/webtotp/run.go` and its tests and rebases on this change.
