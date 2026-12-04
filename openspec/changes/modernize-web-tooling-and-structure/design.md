# Design

## Context

See `proposal.md` for the motivation. Facts that shape the approach:

- `npm audit` (against the npm registry) reports GHSA-6jcc-5g8w-32mx for `i18next <26.3.4`. The installed `react-i18next` 15.7.4 declares the peer `i18next >= 23.4.0`. `react-i18next` 17 requires `i18next >= 26.2.0`; `react-i18next` 18 requires `i18next >= 27`, and `i18next` 27 requires Node 22.
- The project registry mirror does not implement the audit endpoint; audits must use `--registry=https://registry.npmjs.org`.
- `web/package.json` runs ESLint on `src` only, with `ESLINT_USE_FLAT_CONFIG=false`. `.eslintrc.cjs` loads the TypeScript parser and the `react-hooks` plugin (5.2.0, which provides `recommended-latest`), declares a `react` setting without the React plugin, and enables no shared configuration. `eslint-plugin-react-refresh` is installed but unused. `@eslint/js` and `globals` are present only as dependencies of ESLint.
- `tsconfig.json` holds the `src` options with `noEmit` and references `tsconfig.node.json`, which is `composite` without `noEmit`. `npm run build` runs `tsc` without `-b`, which ignores references; `tsc -b` on this layout would emit `vite.config.js` next to its source. The web tests transpile with their own options and do not read any tsconfig. The Docker web stage copies the whole `web` directory and runs `npm run build`.
- `web/src` contains 27 uses of `any`, in the stores, the API client and auth service, and the i18n setup; 3 of them are not matched by a `: any` or `as any` search.
- `index.css` defines `.btn-secondary` twice. The later rule sets the background, text color, border, and corner radius; the earlier one still supplies the padding, font weight, transition, and focus ring.
- The OTP ticker, card rendering, the floating action group, and five dialogs (add account, delete confirmation, platform management, platform editor, and settings) all live in `Dashboard.tsx`, which subscribes to whole Zustand stores.
- `dashboard-floating-actions` (PR #19) added `web/src/components/common/FloatingActionButton.tsx` and, in `Dashboard.tsx`, the group markup between the page heading and the search field plus `refreshAll()` with its `manualRefreshPending` busy state. Card menus and the header dropdown use `z-20` above the group's `z-10`, dialogs use `z-30`, and `html { scroll-padding-bottom: 10rem }` in `index.css` keeps focused controls clear of the group. The `account-dashboard-actions` spec defines this behavior.
- `validate-secrets-and-protect-platforms` changes the add-account validation, the platforms store, and the types; `fix-web-session-and-code-refresh` changes store shapes, Dashboard error handling, and the per-card unavailable state, and moves copying, form validation, and the settings dialog's state into `.ts` modules. This change starts after both to avoid rework.

## Goals / Non-Goals

**Goals:**

- `npm audit` reports no known vulnerability in runtime dependencies.
- Lint covers every source, test, and configuration file of the web app and fails on any warning; type checks cover `src` and `vite.config.ts`.
- The dashboard is split into units small enough to change one concern at a time.

**Non-Goals:**

- Behavior changes. Every browser flow must look and act the same after this change.

## Decisions

### 1. Smallest upgrade that fixes the advisory

Upgrade `i18next` to the latest 26.x (at least 26.3.4) and keep `react-i18next` at 15.x, whose peer range accepts it. `i18next` 26 keeps Node 20.19 support; 27 needs Node 22 and `react-i18next` 18. The `init` options in `web/src/i18n/index.ts` are checked against the 26 migration notes; plural keys and the `useSuspense: false` setting stay. If `tsc -b` or the web tests fail with `react-i18next` 15 against `i18next` 26, `react-i18next` moves to the latest 17.x in the same task, and the PR records the failure that required it.

### 2. Flat ESLint configuration

`eslint.config.js` ignores `dist` and composes:

- `@eslint/js` recommended for every file, with Node globals and CommonJS parsing for `*.cjs` files, including `test/*.cjs`;
- `typescript-eslint` `recommendedTypeChecked` for `src/**/*.{ts,tsx}` and `vite.config.ts`, with `parserOptions.projectService` so each file is checked against its own tsconfig;
- browser globals, `react-hooks` `recommended-latest`, and `react-refresh` `only-export-components` as a warning for `src`.

Globals come from the `globals` package. `@eslint/js` becomes a direct dev dependency on the same major version as ESLint. The existing unused-variable rule is kept. The `lint` script becomes `eslint . --max-warnings 0`, and `lint:fix` adds `--fix`. New findings are fixed in this change, not suppressed, except where a rule conflicts with an intentional pattern; each suppression has a reason.

### 3. Build and dev server

- The TypeScript configuration follows the current Vite template: `tsconfig.json` lists no files and references `tsconfig.app.json` (today's `src` options) and `tsconfig.node.json` (`vite.config.ts`, with Node types). Neither is `composite`; both set `noEmit` and keep their `tsBuildInfoFile` under `node_modules/.tmp`, so `tsc -b` writes nothing into the source tree. `build` becomes `tsc -b && vite build`.
- `manualChunks(id)` returns `react` for `react`/`react-dom`/`scheduler`, `router` for `react-router`, `i18n` for `i18next`/`react-i18next`, and `undefined` otherwise.
- `vite.config.ts` uses `defineConfig(({ mode }) => { const env = loadEnv(mode, process.cwd(), ''); ... })` so `web/.env` values apply; the process environment still wins. `server.host` is `env.VITE_DEV_HOST || 'localhost'`, and `allowedHosts` is removed. README explains `VITE_DEV_HOST=0.0.0.0` for testing from another device.

### 4. Types follow the API

`web/src/types/index.ts` declares `createdAt` and `updatedAt` as `string` and adds `User.isActive`. Store state, actions, and service return types are explicit; `persist` is typed with the state interface. DTOs used only by deleted code are removed. `@typescript-eslint/no-explicit-any`, part of the recommended rules, keeps new `any` out.

The two `.btn-secondary` rules merge into one rule in the components layer that produces the same computed style as today's cascade. Other CSS classes are deleted only when no source file, including class names built from strings, refers to them.

### 5. Dashboard split

| Unit | Responsibility |
| --- | --- |
| `useOtpTicker` | the monotonic ticker, refresh scheduling, and the user-started refresh behind "Refresh all codes" with its busy state |
| `AccountCard` | one binding with its code, countdown, unavailable state, copy, and delete action; subscribes only to its own code entry |
| `BindAccountModal` | the add-account form, including inline platform creation |
| `ConfirmDeleteModal` | confirmation for bindings and platforms |
| `PlatformManager` / `PlatformEditor` | platform list, rename, and delete |

Each unit receives data through props or narrow selectors (`useStore(s => s.otpData.get(id))` with shallow comparison). Pure helpers (code formatting, remaining-time calculation, error selection) move to modules tested with `node --test`, next to the copy and validation modules that `fix-web-session-and-code-refresh` added.

`Dashboard.tsx` keeps the page heading, the floating action group built from the existing `FloatingActionButton`, the search field, and the grid. The split keeps the group's DOM position between the heading and the search field, the `z-10` / `z-20` / `z-30` order, and the `scroll-padding-bottom` rule, so the keyboard-order and layering scenarios of `account-dashboard-actions` still hold.

## Risks / Trade-offs

- [The refactor changes behavior unintentionally] → No visible change is allowed; the browser regression check in the tasks walks every dashboard flow in both themes and widths, and existing store tests must pass unchanged.
- [Type-checked lint rules surface many findings at once] → They are fixed in this change; the scope is the web app's ~3,000 lines.
- [Merging `.btn-secondary` or deleting CSS changes the look] → The browser check compares computed styles of secondary buttons with the base commit in both themes, including hover and focus.
- [`react-i18next` 15 predates `i18next` 26, so its types or runtime may not match] → The type check, the web tests, and the language switch in the browser check decide, with 17.x as the planned fallback.
- [The dev server no longer listens on the LAN by default] → One documented variable restores it.
