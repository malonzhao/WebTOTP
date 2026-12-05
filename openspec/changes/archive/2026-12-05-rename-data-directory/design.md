# Design

## Context

The database location is defined in four places: the fallback in `internal/store/open.go` (`ResolveDatabasePath` joins the home directory with `.otp/otp.db`), the image (`docker/Dockerfile` creates `/root/.otp` owned by 65532 with mode `0700` and sets `DATABASE_URL=file:/root/.otp/otp.db`), `docker/docker-compose.yaml` (named volume `webtotp-data` mounted at `/root/.otp`), and `.env.example`. The journal and lock file names are derived from the database path (`<path>-journal`, `store.LockPath` → `<path>.lock`), and the container's ownership handover (`planOwnership`) covers exactly the database path, its journal, and its lock file. CI, the release workflow, the Makefile, and the web app do not reference the path.

The owner chose a clean switch (see proposal.md, Non-goals): no detection, fallback, or migration of the old location.

## Goals / Non-Goals

**Goals:**
- One name for the data location everywhere outside the archive: directory `.WebTOTP`, file `data.db`.
- A documented, tested manual migration for each deployment type, so that the breaking change does not cost anyone their data.

**Non-Goals:**
- Any runtime code that knows about `.otp` or `otp.db`.

## Decisions

### Change only the constants; derive everything else
`ResolveDatabasePath` switches to `filepath.Join(home, ".WebTOTP", "data.db")`. The journal, lock file, and ownership plan already derive from the path, so they become `data.db-journal` and `data.db.lock` with no further code changes. No new constant or configuration option is introduced.

Alternative: a configurable data directory variable next to `DATABASE_URL`. Rejected: `DATABASE_URL` already covers a custom location.

### Keep the Compose volume name, move its mount point
`webtotp-data` stays the volume name; only the mount target changes to `/root/.WebTOTP`. After an upgrade, the existing volume (holding `otp.db`) is mounted at the new directory, so the migration is a rename inside the same volume rather than a copy between volumes.

Alternative: a new volume name. Rejected: it would leave existing data in an orphaned volume that `docker volume prune` can delete.

### Migration uses the tools the README already relies on
The image has no shell, so the README migration for Compose follows the existing pattern of `docker compose cp`: before updating, stop the service and copy `/root/.otp/otp.db` out of the old container; after updating, `docker compose create`, copy the file to `/root/.WebTOTP/data.db`, then start. The ownership handover at startup fixes the owner of the copied file, as it already does for the existing migration. For a host directory mounted with `-v`, stop the container, rename `otp.db` to `data.db` (and `otp.db-journal` to `data.db-journal` if present) with `sudo`, because the files belong to UID 65532, then mount the directory at `/root/.WebTOTP`. For the executable, move `~/.otp/otp.db` to `~/.WebTOTP/data.db`. The note also states that setting `DATABASE_URL` to the old path keeps using it.

Alternative: a helper container (`busybox`) to rename the file inside the volume. Rejected: it adds an image the project does not otherwise use.

### Rename test-only file names too
All `otp.db` names in tests become `data.db` with a mechanical replacement over non-archive files, then a `grep` confirms that `.otp` and `otp.db` remain only under `openspec/changes/archive/` and in the README upgrade note that names the old location. Tests that assert the default location (`TestDefaultDatabaseUnderHome`, `open_test.go`, the rotate-key flock test) check the new path; one test asserts that a database at the old default location is not opened or changed.

## Risks / Trade-offs

- [An upgraded deployment that skips the README note starts with an empty database and a new `admin`, which looks like data loss] → The upgrade note sits at the top of the existing upgrade notes in both READMEs and is called out as breaking; the old file stays untouched in the same directory or volume, so following the note later still recovers the data. The release that ships this change must name the breaking change in its notes.
- [The new server writes its own `data.db` before the user migrates, and the user then copies the old file over it] → The note tells users to migrate before the first start; if a new database already exists, the copy replaces it, which is the intended result. The `-journal` file of the new database could be left behind only after an unclean stop; the note says to stop the service first.
- [Renaming `otp.db` without its hot journal after an unclean stop could lose the last transaction] → The note renames `otp.db-journal` together with `otp.db` when it exists.
- [A stale `otp.db.lock` and `otp.db` stay in the data directory after migration] → Harmless; the note says they can be deleted once the migrated data is checked.

## Migration Plan

1. Implement and verify on a `refactor/` or `feat/` branch per the project rules: `make lint`, `make test`, `make build`.
2. Build the image locally and verify: a fresh volume gets `/root/.WebTOTP/data.db`; each README migration path (Compose named volume from a v1.2.0-style container, host directory, executable) brings an existing account and binding over; a v1.2.0 Compose file with only the tag changed starts a new database and leaves `otp.db` untouched.
3. The release that includes this change is decided separately; its notes must flag the breaking change.

Rollback: an older image or executable still reads the old location, which the migration leaves in place for the host-directory and executable paths. After a Compose migration the old `otp.db` also remains in the volume, but changes made after the upgrade exist only in `data.db`; rolling back then means copying `data.db` back to `otp.db`.
