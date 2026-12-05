# Tasks

## 1. Dependencies

- [x] 1.1 Upgrade `i18next` to the latest 26.x per design decision 1, remove `date-fns` and `prettier`, set `engines.node` to `^20.19.0 || >=22.12.0`, and regenerate `web/package-lock.json`. Verify that `npm --prefix web audit --omit=dev --registry=https://registry.npmjs.org` reports no vulnerabilities, that `npm --prefix web ls i18next react-i18next` reports no invalid peer, that the version in `web/.nvmrc` satisfies `engines.node`, and that `npm --prefix web test` and `npm --prefix web run build` pass; if they fail only because of `react-i18next` 15, apply the 17.x fallback and record the failure.

## 2. Lint and build tooling

- [x] 2.1 Replace `.eslintrc.cjs` with `eslint.config.js` per design decision 2, swapping the parser and plugin packages for `typescript-eslint` and adding `@eslint/js` and `globals` as direct dev dependencies, and change the `lint` and `lint:fix` scripts to lint the whole web app with `--max-warnings 0`. Fix every finding, including any `exhaustive-deps` warning left after the rebase (one in `UserSettingsForm.tsx` on `bfd5986`). Verify that `npm --prefix web run lint` exits 0 without the eslintrc deprecation warning, and that a deliberate unused variable in `vite.config.ts` and in `test/auth-harness.cjs` makes it fail.
- [x] 2.2 Move to the `tsconfig.json` / `tsconfig.app.json` / `tsconfig.node.json` layout per design decision 3, switch the build to `tsc -b`, fix `manualChunks`, and make `vite.config.ts` use `loadEnv`, `VITE_DEV_HOST`, and the default host check. Document both variables in `web/.env.example` and the development sections of `README.md` and `README.zh-CN.md`. Verify that `npm --prefix web run build` type-checks `vite.config.ts` (introduce a deliberate type error locally to confirm it fails), leaves `git status --short web` without new files, produces no empty chunk, that `docker build -f docker/Dockerfile .` still builds the web stage, and that `VITE_API_PROXY_TARGET` set only in `web/.env` is used by `npm --prefix web run dev`.

## 3. Types and dead code

- [x] 3.1 Replace every `any` in `web/src` with explicit types per design decision 4. Verify that `npm --prefix web run lint` passes with `@typescript-eslint/no-explicit-any` enabled, that `grep -rnw any web/src` lists only words in comments or strings and justified cases recorded in the PR, and that `npm --prefix web run build` passes.
- [x] 3.2 Delete dead code and styles after confirming with `grep` on the rebased head that each item has no remaining use: `AuthService.refresh`, unused store actions and DTOs, unused CSS classes, and unused `ImportMetaEnv` entries. Merge the two `.btn-secondary` rules per design decision 4. Verify with `npm --prefix web run lint`, `npm --prefix web run build`, `npm --prefix web test`, and the computed-style comparison in 5.2.

## 4. Dashboard structure

- [x] 4.1 Extract `useOtpTicker`, including `refreshAll()` with its forced refresh and busy state, and the pure helpers, with `node --test` coverage for the helpers. Verify with `npm --prefix web test`.
- [x] 4.2 Extract `AccountCard`, `BindAccountModal`, `ConfirmDeleteModal`, `PlatformManager`, and `PlatformEditor` per design decision 5, with narrow selectors, keeping the floating action group's position and layering. Verify with React DevTools' highlight-updates option that only code cards re-render on a tick, that `Dashboard.tsx` is below 250 lines, and in the browser check of 5.2 that the group's keyboard order and layering are unchanged.

## 5. Integration checks

- [x] 5.1 Run `make lint`, `make test`, `make build`, and `openspec validate modernize-web-tooling-and-structure --strict` on the final local head. Verify that all pass and record the head SHA.
- [x] 5.2 Browser regression check against `bin/webtotp` in both themes and at 375 px and desktop widths, using the keyboard: sign-in, search, load more, add an account and refresh all codes from the floating group (including its tooltips, its keyboard position between the heading and the search field, and menus and dialogs layered above it), delete an account, inline and managed platform creation, rename and delete a platform, copy a code, change username and password, switch language, and sign out. Compare the computed styles of a secondary button (default, hover, and focus) and of the sign-in inputs with the base commit in both themes. Verify that each flow behaves and looks as on the base commit and record the observations.

## Workflow follow-up

- Branch `refactor/modernize-web-tooling-and-structure` from the verified stable `main` only after `validate-secrets-and-protect-platforms` and `fix-web-session-and-code-refresh` have merged.
- The PR body records the background, scope, base and head SHAs, the audit output, the evidence from groups 1–5, and remaining limitations.
