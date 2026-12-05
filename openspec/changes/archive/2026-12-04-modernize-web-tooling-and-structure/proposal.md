## Why

The web app's tooling lets problems through, and its structure makes every fix risky:

- `i18next` 25 has a moderate advisory (GHSA-6jcc-5g8w-32mx, fixed in 26.3.4).
- ESLint 9 runs the deprecated eslintrc format, which ESLint 10 removes. No recommended rule sets are enabled, and `--max-warnings 4` lets new warnings in; one `exhaustive-deps` warning is already present.
- `tsc` runs without `-b`, so `vite.config.ts` is never type-checked. ESLint covers only `src`, so the configuration files and the web tests are never linted.
- `manualChunks` produces an empty `vendor` chunk.
- `date-fns` and `prettier` are installed but unused. `engines` allows Node versions on which Vite 7 fails.
- `VITE_API_PROXY_TARGET` in `web/.env` is ignored, although README says web settings belong there. The dev server listens on all interfaces with host checking disabled.
- Stores and services use `any`. Date fields are typed `Date` but arrive as strings.
- Dead code includes an unused `AuthService.refresh` that would bypass refresh coalescing if called.
- `Dashboard.tsx` has 879 lines and 19 state variables (counted on `bfd5986`), and it subscribes to whole stores, so the entire page re-renders every second.

## What Changes

- Upgrade `i18next` to 26.x (at least 26.3.4), the smallest version that fixes the advisory. `react-i18next` stays at 15.x, whose peer range accepts it, unless type checks or tests fail against it. Remove `date-fns` and `prettier`.
- Move ESLint to a flat `eslint.config.js` with the recommended JavaScript, `typescript-eslint`, React Hooks, and React Refresh rules, adding the `@eslint/js`, `typescript-eslint`, and `globals` dev dependencies in place of the separate parser and plugin. Lint the whole web app, including the tests and configuration files, with `--max-warnings 0`.
- Adopt the Vite template's TypeScript project layout (`tsconfig.app.json` and `tsconfig.node.json` referenced from `tsconfig.json`) and build with `tsc -b`, so `vite.config.ts` is checked. Replace the broken `manualChunks` with a function that splits React, the router, and i18n.
- Set `engines.node` to `^20.19.0 || >=22.12.0`.
- `vite.config.ts` loads `web/.env` with `loadEnv`. The dev server listens on `localhost` unless `VITE_DEV_HOST` is set, and keeps Vite's host check. `web/.env.example` documents both variables.
- Replace `any` with types that match the API (dates as ISO strings, `User.isActive`), and delete dead code and unused CSS. Merge the two `.btn-secondary` rules into one that keeps today's computed style.
- Split `Dashboard.tsx` into `useOtpTicker`, `AccountCard`, `BindAccountModal`, `ConfirmDeleteModal`, `PlatformManager`, and `PlatformEditor`, keeping the floating action group in place. Use selector subscriptions so only code cards re-render on each tick.
- No user-visible behavior changes.

## Non-goals

- Vite 8, Tailwind CSS 4, TypeScript 7, ESLint 10, `i18next` 27 (which needs Node 22), and React Router upgrades (decided: later).
- Component tests that need a DOM library. Logic moved out of components is tested with the existing `node --test` setup.
- Any change to what the user sees or to the API. Restyling the sign-in and settings inputs with the shared `.field` style changes their look, so it belongs to `improve-web-feedback-i18n-and-accessibility`, which plans visible changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. This change has no spec-level behavior change (`skip_specs: true`).

## Impact

- **Dependencies**: `i18next` upgraded (and `react-i18next` only if needed, see design decision 1); `@eslint/js` (today only a transitive dependency of ESLint), `typescript-eslint`, and `globals` added as dev dependencies; `@typescript-eslint/parser`, `@typescript-eslint/eslint-plugin`, `date-fns`, and `prettier` removed; `web/package-lock.json` regenerated.
- **Code**: `web/eslint.config.js` (new), `web/.eslintrc.cjs` (removed), `web/package.json`, `web/vite.config.ts`, `web/tsconfig.json`, `web/tsconfig.app.json` (new), `web/tsconfig.node.json`, `web/src/**`, `web/test/*.cjs` (lint findings only), `web/.env.example`, the development sections of `README.md` and `README.zh-CN.md`.
- **Related changes**: the split preserves the `account-dashboard-actions` behavior added by `dashboard-floating-actions` (PR #19).
- **Order**: sixth of the planned changes. It starts after `validate-secrets-and-protect-platforms` and `fix-web-session-and-code-refresh` merge, because both edit `Dashboard.tsx`, the stores, and the types; `fix-web-session-and-code-refresh` also moves copying, form validation, and the settings dialog's state into `.ts` modules that this split reuses. `engines.node` must accept the Node 22 version that `harden-release-pipeline` pins in `web/.nvmrc`. The README edits rebase on `secure-container-deployment`. `improve-web-feedback-i18n-and-accessibility` starts after this change merges.
