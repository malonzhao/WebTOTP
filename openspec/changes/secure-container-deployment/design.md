# Design

## Context

See `proposal.md` for the motivation and `specs/server-runtime/spec.md` for the required behavior. Facts that shape the approach:

- `docker/docker-compose.yaml` mounts `./data:/root/.otp`; Compose resolves it to `docker/data`, where `otp.db` is tracked. That database holds an `admin` account with the password `admin123`. Because it is already initialized, `checkFirstRun` in `cmd/webtotp/run.go` only warns about published secrets and ignores `ADMIN_PASSWORD`. README tells users to edit the secrets in `docker/docker-compose.yaml` itself.
- `.gitignore` ignores `/data` only at the root; its unanchored `.env` rule already ignores `docker/.env`, and `web/.gitignore` ignores `web/.env.local`. `.dockerignore` already excludes `docker`, `data`, `testdata`, `**/.env`, and `**/.env.*`.
- The runtime image is `gcr.io/distroless/static-debian12` with `HOME=/root` and `DATABASE_URL=file:/root/.otp/otp.db`. It has no shell, so neither an entrypoint script nor `chown` in a `RUN` step is available in the final stage. In distroless images `/root` is owned by root with mode `0700`, so an unprivileged process cannot reach `/root/.otp` unless the image changes that mode.
- Existing deployments' volumes hold root-owned files. Since `harden-authentication-and-secrets`, the server creates database directories `0700` and files `0600`, and at every start tightens an existing database file owned by the process user to `0600`; `otp.db.lock` is created `0644`. Once that release runs, existing volumes hold root-owned `0600` files that an unprivileged user cannot read without an ownership change.
- `cmd/webtotp/run.go` parses one flag (`--web-dir`) and dispatches one subcommand, `rotate-key`, added by `harden-authentication-and-secrets`; this change adds `healthcheck` and `--version` through the same dispatch. `rotate-key` is dispatched first and takes the same database lock; README runs it as root with `docker compose run`. For the server, `run` resolves the database path and then calls `store.LockDatabase`, which creates the directory and `otp.db.lock` before the database is opened.
- Go 1.16 and later apply `syscall.Setuid`, `Setgid`, and `Setgroups` to all threads on Linux.
- The CI smoke test already proves the server is up by requesting `/` and an unknown `/api` route, and signs in through `POST /api/auth/login` with the `ADMIN_PASSWORD` it sets.

## Goals / Non-Goals

**Goals:**

- No database is ever written into a tracked path by the documented setup.
- The server process never runs as root in the published image, without any manual step for existing deployments.
- Orchestrators can see the container's health and version.

**Non-Goals:**

- Read-only root filesystem, seccomp, or capability profiles in Compose. Users can add them; the image does not require extra privileges after the drop.
- Supporting a privilege drop outside the container. The drop only happens when `WEBTOTP_RUN_AS` is set, which only the image sets.

## Decisions

### 1. Named volume and a Compose-local `.env`

The Compose file becomes:

- `image: ghcr.io/malonzhao/webtotp:${WEBTOTP_TAG:-latest}`
- `env_file: .env`, with `ENCRYPTION_KEY: ${ENCRYPTION_KEY:?...}` and the same for `JWT_SECRET` and `JWT_REFRESH_SECRET`, so a missing value stops `docker compose up` with a message, before a container is created
- `volumes: [webtotp-data:/root/.otp]` and a top-level `webtotp-data` volume
- `restart: unless-stopped`
- `container_name: webtotp` stays, so `docker logs webtotp` in README keeps working

`docker/.env.example` lists the variables with generation commands and uses the `CHANGE_ME_` placeholders that `config.PublishedSecrets` lists, so an unedited copy is refused on a new database. `docker/data/` becomes ignored; `docker/.env` already is. The tracked `docker/data/otp.db` is removed with `git rm`.

Migration for existing Compose users, documented in both READMEs and the PR. The pull removes the tracked `docker/data/otp.db`: git deletes it when it is unchanged and refuses the pull when it differs. The pull also replaces `docker/docker-compose.yaml`, where README told users to put their secrets. So the backup is required:

1. Before pulling: `docker compose down`, copy the three secret values out of `docker/docker-compose.yaml`, `cp docker/data/otp.db ~/otp.db.backup`, then `git checkout -- docker/docker-compose.yaml docker/data/otp.db`.
2. After pulling: create `docker/.env` with the same three values, run `docker compose create`, `docker compose cp ~/otp.db.backup webtotp:/root/.otp/otp.db`, then `docker compose up -d`.

Alternatives considered:
- **Keep the bind mount at `./data` and only untrack the file**: a later `git pull` that removes the tracked file can delete or conflict with the user's database, and the path stays inside the work tree. Rejected (decided with the user).
- **Bind-mount a path outside the repository**: requires every user to choose and create a host path. A named volume works out of the box.

### 2. The server drops privileges itself

The image sets `ENV WEBTOTP_RUN_AS=65532:65532`. After resolving the database path and before `store.LockDatabase` creates the directory or the lock file, `run` checks the conditions below. `rotate-key` performs the same drop before it takes the lock, so running it as root through `docker compose run` leaves no root-owned files. `healthcheck` and `--version` open no files and skip the drop.

- if `WEBTOTP_RUN_AS` is unset, or the process is not running as UID 0, it does nothing;
- otherwise it resolves the database directory, creates it if needed, changes the owner of the directory and of `otp.db`, `otp.db-journal`, and `otp.db.lock` (when present) to 65532:65532, and then calls `Setgroups([])`, `Setgid(65532)`, `Setuid(65532)`. Any failure stops startup with a message naming the step and the path.

Only those files are changed, not a recursive walk, so a user who mounted a larger directory by mistake does not have unrelated files changed. A file that is a symbolic link is not followed.

The final image stage gets `/root` with mode `0711` and `/root/.otp` owned by 65532 by copying a prepared directory tree from the build stage: the build stage creates `/rootfs/root` (root, `0711`) and `/rootfs/root/.otp` (65532, `0700`), and the final stage copies it with `COPY --from=build /rootfs/ /`, which keeps those owners and modes. Copying onto `/root` itself, or passing `--chown` for the whole tree, does not work: BuildKit leaves the metadata of an existing destination directory unchanged, and `--chown` would also give `/root` to 65532. A new named volume is then initialized with the right owner. A task verifies the resulting modes in the exported image filesystem.

Alternatives considered:
- **Set `USER 65532` in the image and document a `chown` step**: upgrades through `:latest` would fail until users act. Rejected (decided with the user).
- **An entrypoint using `su-exec` or `gosu`**: needs a shell-capable base image and another binary. Rejected; the Go server can do the same in a few system calls.

### 3. `healthcheck` probes the running server

`webtotp healthcheck` reads `PORT` (default 8080) from the environment and `.env`, sends `GET /api/` to `127.0.0.1:<port>` with a 3-second timeout, and exits 0 when it receives an HTTP response with a JSON content type. That proves the server accepts connections and routes API requests, whether or not a web bundle is present. The Dockerfile declares `HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/usr/local/bin/webtotp", "healthcheck"]`.

Alternative: a dedicated `/healthz` or `/api/health` route that also pings the database. Rejected for now: it would need an exception in the bearer-protection and web-routing requirements that `harden-authentication-and-secrets` tightened. The local database file rarely fails independently of the process, and failures show up as 500 responses.

### 4. Version injection

`cmd/webtotp` gets `var version = "dev"`, set with `-ldflags "-X main.version=..."`. `make build` passes `$(shell cat VERSION)`; the Dockerfile takes `ARG VERSION=dev`; `build-images.yml` and the CI image job pass `VERSION` read from the checked-out file. `webtotp --version` prints it, and the `server started` log entry includes `version`.

### 5. Ignore rules

`.gitignore` adds `docker/data/`, `*.db` with `!testdata/*.db`, and `.env.*` with `!.env.example` and `!**/.env.example`; the existing `.env` rule already covers `docker/.env`. `.dockerignore` already excludes these paths and does not change. A test is not needed; `git check-ignore` covers it in the tasks.

## Risks / Trade-offs

- [Compose users who skip the migration start with an empty database] → The first start then refuses published secrets or creates a new administrator, which makes the problem visible immediately. README and the PR put the backup step first, because the pull deletes the unchanged tracked file and refuses to run while it differs.
- [Changing ownership of a mounted directory surprises a user who shares it with the host] → Only the database files and their directory are changed, and only when the image's default `WEBTOTP_RUN_AS` is in effect. README documents `--user` for users who manage ownership themselves.
- [Rootless Docker or user namespaces map UID 65532 to an unexpected host UID] → Inside the container the drop behaves the same; host-side ownership follows the runtime's mapping, which is the expected behavior for those setups.
- [The health check does not detect a broken database file] → Documented. The probe can be extended with a database ping in a later change once a health route is specified.

## Migration Plan

1. Upgrade notes in both READMEs and the PR body: the Compose migration in decision 1; `docker run` users need no change; the process now runs as UID 65532. The GitHub Release notes are generated by the release workflow; adding these steps to a published release needs the user's explicit authorization.
2. Rollback: v1.2.0 runs as root and can read files owned by 65532, so switching the image back needs no ownership change.
