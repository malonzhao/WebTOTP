# Tasks

## 0. Prerequisite

- [x] 0.1 Base `refactor/rename-data-directory` on the latest verified remote `main` (currently `652e5a074b2c3841ddc28ce5ef66ae945c98be56`, PR #52) after confirming its CI passed, and record the base SHA

## 1. Default location and image

- [x] 1.1 Change the fallback in `internal/store/open.go` (`ResolveDatabasePath` and its comment) to `.WebTOTP/data.db` (design: change only the constants), update `open_test.go` and `TestDefaultDatabaseUnderHome` to expect the new path, and add a test that with only `${HOME}/.otp/otp.db` present and no `DATABASE_URL` the server creates `${HOME}/.WebTOTP/data.db` and leaves the old file byte-for-byte unchanged; verify with `make test`
- [x] 1.2 In `docker/Dockerfile`, create `/rootfs/root/.WebTOTP` (owner 65532, mode `0700`) instead of `.otp` and set `DATABASE_URL=file:/root/.WebTOTP/data.db`; mount `webtotp-data` at `/root/.WebTOTP` in `docker/docker-compose.yaml`, keeping the volume name; update the comment and example in `.env.example`; verify with `make build` and a local image build that a fresh container creates `/root/.WebTOTP/data.db` owned by 65532
- [x] 1.3 Replace every remaining `otp.db` with `data.db` and `.otp` with `.WebTOTP` in Go tests (`internal/store`, `internal/config`, `cmd/webtotp`); verify with `make lint`, `make test`, and a `grep -rnE '\.otp\b|otp\.db'` over the repository outside `openspec/changes/archive/` that returns only the intended old-location references (the new test from 1.1 and the README upgrade note)

## 2. Documentation

- [x] 2.1 Update `README.md` and `README.zh-CN.md`: the `docker run` example and mount text, the image's `DATABASE_URL`, the variable table row, the privilege-drop file names, the rotate-key lock file name and both backup examples, and the existing Compose-volume migration commands, all to `/root/.WebTOTP`, `~/.WebTOTP/data.db`, and `data.db`; verify that both files say the same thing and that the grep from 1.3 shows no stale path in them
- [x] 2.2 Add a breaking-change upgrade note at the top of the upgrade notes in both READMEs with the migration for Compose (copy out with `docker compose cp` before updating, `docker compose create`, copy in as `data.db`, start), for a host directory (stop, `sudo mv` `otp.db` and any `otp.db-journal`, remount at `/root/.WebTOTP`), and for the executable (`mv ~/.otp/otp.db ~/.WebTOTP/data.db`), plus the `DATABASE_URL` alternative and what happens when the note is skipped (design: migration); verify that the commands run as written in 3.2

## 3. Integration acceptance

- [x] 3.1 Run `make lint`, `make test`, and `make build` on the implementation head and confirm all pass
- [x] 3.2 With the locally built image and an image built from the base commit, in isolated volumes and directories with an existing account and binding created by the base image, verify each README migration path (Compose named volume, host directory with root-owned and 65532-owned files, executable) brings the account and binding over and the codes match; verify that a v1.2.0-style Compose file with only the tag changed starts a new database and leaves `otp.db` unchanged (spec `server-runtime` "Existing Compose file")
- [x] 3.3 Confirm `CLAUDE.md`, `CLAUDE.local.md`, `AGENTS.md` (if present), and the project memory still contain no reference to the old location; record the result in the PR

## Workflow follow-up

- Follow the OpenSpec closing sequence in `CLAUDE.local.md` on `refactor/rename-data-directory`.
- The PR description flags the breaking change; bumping `VERSION` and its release notes are decided separately.
