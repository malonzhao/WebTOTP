# Proposal

## Why

The data directory `.otp` and the file name `otp.db` carry the old, generic name from before the project became WebTOTP (`unify-project-naming` renamed the image, module, and executable, but left the data location as it was). A hidden `.otp` directory in the home directory does not say which application owns it. The owner has decided to move the data location to `.WebTOTP/data.db`, and to do it as a clean switch without a compatibility path.

## What Changes

- **BREAKING**: Without `DATABASE_URL`, the server and `webtotp rotate-key` use `${HOME}/.WebTOTP/data.db` (`USERPROFILE` on Windows) instead of `${HOME}/.otp/otp.db`. The old location is no longer read, detected, or migrated; an existing `~/.otp/otp.db` is ignored, and a server started without moving it creates a new, empty database.
- **BREAKING (container)**: The image sets `DATABASE_URL=file:/root/.WebTOTP/data.db` and prepares `/root/.WebTOTP` (owned by 65532, mode `0700`) instead of `/root/.otp`. A `docker run -v …:/root/.otp` command or a Compose file written for earlier releases no longer reaches the stored data; `docker/docker-compose.yaml` mounts its named volume at `/root/.WebTOTP`. The `server-runtime` promise that v1.2.0 container commands keep working without edits is withdrawn.
- The files next to the database follow the new name: `data.db-journal` and the lock file `data.db.lock`. The ownership handover at container start covers these names; a leftover `otp.db` in the mounted directory is left untouched like any other file.
- README (both languages): every path, command, and backup example uses `/root/.WebTOTP`, `~/.WebTOTP/data.db`, and `data.db`; the `DATABASE_URL` row of the variable table states the new defaults; a new upgrade note tells users of earlier releases how to move their data (host directory, named volume, executable) before starting the new version, and what happens if they don't.
- `.env.example` default comment and example value, the `ResolveDatabasePath` default, and all tests use the new directory and file name. Test-only temporary file names `otp.db` are renamed to `data.db` as well so the repository has one name for the database file.
- Archived OpenSpec changes under `openspec/changes/archive/` keep their old text as history.

## Non-goals

- Automatic migration, fallback to the old location, or a startup warning when `~/.otp/otp.db` or `/root/.otp/otp.db` exists. The owner chose a clean switch; the README upgrade note is the only migration aid.
- Changing the `DATABASE_URL` variable, its `file:` syntax, or the database format. A deployment that sets `DATABASE_URL` explicitly keeps using that path unchanged.
- Bumping `VERSION` or publishing a release. The release that ships this change is decided separately and must call out the breaking change.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `data-persistence`: the default database location changes from `${HOME}/.otp/otp.db` to `${HOME}/.WebTOTP/data.db`, and the scenarios use the new paths.
- `server-runtime`: the container keeps its database at `/root/.WebTOTP/data.db`; the "Container interface is unchanged" requirement drops the promise that v1.2.0 mounts at `/root/.otp` keep working, and the privilege-drop scenario refers to the new mount point.

## Impact

- Code: `internal/store/open.go` (default path), `docker/Dockerfile`, `docker/docker-compose.yaml`, `.env.example`.
- Tests: `internal/store`, `internal/config`, `cmd/webtotp` tests that name `.otp` or `otp.db`.
- Docs: `README.md`, `README.zh-CN.md`.
- Specs: `openspec/specs/data-persistence/spec.md`, `openspec/specs/server-runtime/spec.md`.
- Project rules (`CLAUDE.md`, `CLAUDE.local.md`) and the project memory do not mention the data path today; they need no edit. This is rechecked during implementation.
- Users: every existing deployment that relies on the default location or the image's built-in path must move its database by hand when upgrading; the next release containing this change is a breaking release.
