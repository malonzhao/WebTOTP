# Tasks

## 1. Repository hygiene

- [x] 1.1 Remove `docker/data/otp.db` with `git rm`, and extend `.gitignore` with `docker/data/`, `*.db` (keeping `!testdata/*.db`), and `.env.*` (keeping `.env.example` files), without committing unrelated local edits of that file. Verify with `git check-ignore -v docker/data/otp.db otp.db .env.local`, paths that only the new rules match, and with `git check-ignore -v --no-index testdata/legacy.db docker/.env.example` reporting the negation rules.

## 2. Server commands and privilege drop

- [x] 2.1 Add `var version = "dev"`, `webtotp --version`, and `version` in the `server started` log entry; pass `-X main.version=$(cat VERSION)` from `make build`. Verify with tests for `--version` and the log entry, and that `bin/webtotp --version` prints the content of `VERSION`.
- [x] 2.2 Add `webtotp healthcheck` per design decision 3 and list it and `--version` in `--help`, updating `TestHelpListsBothUsages`. Verify with tests against a running test server (exit 0) and a closed port (non-zero within 3 seconds).
- [ ] 2.3 Implement the privilege drop from design decision 2 behind a Linux build tag, active only when `WEBTOTP_RUN_AS` is set and the process runs as UID 0, with a no-op on other platforms. It runs after the database path is resolved and before `store.LockDatabase`, for the server and for `rotate-key`. Verify with unit tests for the decision logic and file selection (no symlink following, only the listed files), and with the container checks in 3.2.

## 3. Image and Compose

- [ ] 3.1 Update `docker/Dockerfile`: `ARG VERSION=dev` passed to the build, the prepared `/root` (`0711`) and `/root/.otp` (owned by 65532) copied into the final stage, `ENV WEBTOTP_RUN_AS=65532:65532`, and the `HEALTHCHECK`. Pass `VERSION` from `.github/workflows/build-images.yml` and the CI image job. Verify with a local build: list the image filesystem with `docker create` followed by `docker export <container> | tar -tvf - root` to confirm the modes and owners, and check that `docker run --rm <image> --version` prints the version.
- [ ] 3.2 Verify the container scenarios of the `server-runtime` delta with a locally built image: bind mounts whose files are root-owned `0644` and root-owned `0600` (as left by the release that ships `harden-authentication-and-secrets`) from a copy of `testdata/legacy.db` (process runs as 65532, files re-owned, sign-in works); `rotate-key` through `docker compose run` leaving no root-owned files; a fresh named volume; `--user 1000:1000` with a writable and with an unwritable directory; and `docker inspect` reporting `healthy`. Record the commands and output.
- [ ] 3.3 Rewrite `docker/docker-compose.yaml` per design decision 1 and add `docker/.env.example`. Verify that `docker compose config` fails with a message when `docker/.env` is missing a secret, that an unedited copy of `docker/.env.example` makes the server refuse to start on the new volume, and that `docker compose up -d` with generated secrets starts a healthy container.
- [ ] 3.4 Rehearse the Compose migration: on a checkout of the current `main`, put secrets into `docker/docker-compose.yaml` as README instructs and run Compose to create data in `docker/data`, then follow the documented steps, including the pull to this branch. Verify that the user signs in and the same codes appear. Record the steps and output.

## 4. Documentation

- [ ] 4.1 Update the Docker sections of `README.md` and `README.zh-CN.md`: the Compose quick start with `docker/.env`; the Compose migration; the rotate-key steps and the v1.2.0 upgrade note, which still refer to `docker/data` and `docker/docker-compose.yaml`; `docker run` with `-v <dir>:/root/.otp` and no `${HOME}` in `DATABASE_URL`; `PORT`, `WEB_DIR`, `FRONTEND_URL`, `NEW_ENCRYPTION_KEY`, `WEBTOTP_TAG`, and `WEBTOTP_RUN_AS` in the variable table; image pinning; `--user`; and the health check. Verify that both READMEs describe the same steps and variables, and that the variable table covers every variable read in `internal/config/config.go`, `internal/config/rotation.go`, and `cmd/webtotp`.

## 5. Integration checks and pull request

- [ ] 5.1 Run `make lint`, `make test`, `make build`, a local image build, and `openspec validate secure-container-deployment --strict` on the final local head. Verify that all pass and record the head SHA.
- [ ] 5.2 After the user confirms the push, push `feat/secure-container-deployment` based on the verified stable `main`, open a PR with `gh` whose body records the background, scope, base and head SHAs, the evidence from groups 1–5, and remaining limitations. Verify that PR CI, including the image job, passes on that head.

## Workflow follow-up

- The release workflow generates the GitHub Release notes. The PR body and both READMEs carry the Compose migration steps; adding them to the published release notes needs the user's explicit authorization.
- Archive this change after the PR is merged and its merge commit's CI passes.
