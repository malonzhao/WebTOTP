# Acceptance evidence

Evidence collected while implementing this change. It is the source for the PR description.

## 1.1 Baseline

- Base: `83074b64743881ab4e18ca0df08168de79a12d30` on remote `main` (merge commit of PR #10), inspected on 2026-12-02.
- Remote checks on the base (CI run 46895985093): `scope`, `application`, `workflows`, `image`, and `validate` succeeded; `docs` was skipped by the change classifier.
- Acceptance evidence of the latest PR (#10): tested head `ad238296d7cbe5b9c74008539cf83e53036981b4`, acceptance table in the PR body, all selected checks successful. No open PRs and no known regression on `main`.
- Branch: `refactor/rewrite-backend-in-go`, created from the base.
- Local toolchain: Go 1.27.4 (darwin/amd64), Node 24.19.0, pnpm 10.21.0, SQLite 3.51.0, Docker 29.10.1 (x86_64), actionlint 1.7.12.

Results on the base before any change:

| Command | Result |
| --- | --- |
| `pnpm install --frozen-lockfile` | Pass, lockfile up to date |
| `pnpm -F @webtotp/api prisma:generate` | Pass, Prisma Client 6.17.1 |
| `pnpm lint` | Pass |
| `pnpm test` | Pass, API 5 suites and 32 tests |
| `pnpm build` | Pass |

Pre-existing findings: no failures. `apps/web` lint reports one `react-hooks/exhaustive-deps` warning in `UserSettingsForm.tsx`, within its `--max-warnings 4` limit.

Correction to the planning artifacts: the backend has 16 routes (3 auth, 3 users, 5 platforms, 5 bindings), not 14. The specs already describe all 16; the count was corrected in `proposal.md`, `design.md`, and `tasks.md`.

## 1.2–1.4 Characterization of the Node backend

Recorded with `node apps/api/characterization/run-all.cjs` from the Node code at the base commit, using a test-only `ENCRYPTION_KEY` and JWT secrets stored in `golden.json`.

| Artifact | Contents | Checks |
| --- | --- | --- |
| `apps/api/testdata/golden.json` | 11 ciphertexts, 344 TOTP vectors, 9 bcrypt hashes, 31 bcrypt comparisons, 30 duration inputs, 16 tokens, 4 users and 17 bindings of `legacy.db` | The reference codes of the `totp-bindings` spec match (`324550`, `619733`, `582125`, `035672`), and the five RFC 6238 SHA-1 vectors match |
| `apps/api/testdata/legacy.db` | Created by `prisma migrate deploy` and the seed script, then filled through the Node code and API: 4 users (one disabled), 12 platforms, 17 bindings (one encrypted under another key) | `integrity_check` ok, journal mode `delete`, every `createdAt` and `updatedAt` is an integer, `_prisma_migrations` holds `20251020074152_init`, sha256 `60382f88…19771` unchanged by the contract recording |
| `apps/api/testdata/contract.json` | 187 exchanges recorded from `node dist/main.js` on a copy of `legacy.db` | Each of the 16 routes has success and error exchanges; statuses 200, 201, 204, 400, 401, 403, 404, 409, 413, 500; preflight, header set, missing fields, `%` and `_` searches |

Findings that the Go implementation follows:

- `%` and `_` in `search` act as wildcards; matching ignores ASCII case.
- Every response carries the twelve helmet headers and `Access-Control-Allow-Origin` fixed to the configured origin, whatever the request origin.
- A guard rejection has no `error` field in its body; a business 401 has one. A 500 body is `{statusCode, message}`.
- The 404 message names the path without `/api`; a trailing slash still reaches the route; a method mismatch is a 404.
- A platform rename with `{}` returns 200 and leaves `updatedAt` unchanged.
- An empty secret is accepted, stored as `nonce::tag`, and produces codes.
- bcrypt compares the first 72 bytes of a password; `$2y$` hashes do not verify.
- The seeded platforms share one `createdAt`; ties appear in insertion order.
- `JWT_EXPIRES_IN` follows the `ms` grammar: a bare number is milliseconds, and the lifetime is rounded down to whole seconds.

Decisions taken from these findings, recorded in design decision 4 and the `api-conventions` spec:

- `page=1.5` and `page=2abc`, which the Node code read as 1 and 2, return 400 like every other value that is not a positive integer.
- Refresh and logout without any request body return 401 and 200 instead of 500.
- A platform rename with an unknown extra field returns 200 and ignores the field, instead of 500.
- A body that is not sent as `application/json` counts as absent, as it did before, and now yields 400 where a required field is missing.
- HS384 and HS512 tokens, accepted by the Node library default but never issued, are rejected.
