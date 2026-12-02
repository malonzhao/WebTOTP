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
