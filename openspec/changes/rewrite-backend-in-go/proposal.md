## Why

The deployed container runs three processes (supervisord, nginx, and a NestJS API with the Prisma CLI) to serve sixteen endpoints over three tables, and container start depends on shell-driven `prisma migrate` and seed steps. Rewriting the backend in Go as one binary that also serves the built web app removes nginx, supervisord, the Node runtime, and Prisma from the runtime image, while existing users keep their database, configuration, and container interface unchanged.

## What Changes

- Replace the NestJS/Prisma backend in `apps/api` with a Go module in the same directory; remove the Node backend sources, Prisma schema and migrations, and their dependencies in the same change.
- Serve the HTTP API under `/api` and the built web app from one Go process. The web bundle is embedded in the binary by default and can be overridden with a directory at startup.
- Initialize a new SQLite database (schema plus default admin account and platforms) inside the server at startup, and adopt databases created by earlier releases without changing their existing tables or rows.
- Keep in-place upgrade compatibility: the same `otp.db` file, `ENCRYPTION_KEY`, `JWT_SECRET`, `JWT_REFRESH_SECRET`, `JWT_EXPIRES_IN`, `DATABASE_URL`, port 8080, `/root/.otp` volume path, `/api` routes, and response shapes. A database upgraded from an earlier release remains usable by the previous image.
- Keep behavior identical for every request that succeeds today. Requests with missing or wrongly typed required fields, invalid pagination values, or an unknown platform reference return a 4xx response instead of a 500 response.
- Reduce the container to a single process: remove `docker/nginx.conf`, `docker/supervisord.conf`, and `docker/entrypoint.sh`, and rebuild `docker/Dockerfile` as web build, Go build, and a minimal runtime layer.
- Update CI, the change classifier, local development scripts, the Vite dev proxy, and both READMEs for the Go toolchain.
- Record the current external behavior as OpenSpec capabilities, since the project has no specs yet and the rewrite needs a contract to be verified against.

Out of scope: server-side enforcement of username format and password strength rules, request rate limiting, localization of errors beyond login and refresh, removing `encryptedSecret` from API responses, UI changes, and the release version bump.

## Capabilities

### New Capabilities

- `user-auth`: Login, refresh-token rotation, logout, bearer-token protection of API routes, and token signing configuration.
- `user-account`: Reading the current user's profile and changing the username and password.
- `platform-catalog`: Listing, reading, creating, renaming, and deleting the shared platform list, including the effect of deletion on bindings.
- `totp-bindings`: Creating, listing, searching, and deleting a user's TOTP bindings, secret encryption at rest, and single and batch code generation.
- `api-conventions`: The `/api` prefix, error response shape, handling of malformed requests, language negotiation, timestamp format, and API response headers.
- `server-runtime`: Single-process startup, required configuration, listening port, web app delivery with SPA fallback, embedded bundle and directory override, and shutdown.
- `data-persistence`: Database location, first-run initialization and seeding, adoption of databases from earlier releases, stored data formats, and compatibility with the previous image.

### Modified Capabilities

None. `openspec/specs/` is empty.

## Impact

- `apps/api`: all TypeScript sources, tests, Prisma files, and Node configuration are removed; a Go module (`go.mod`, `cmd/`, `internal/`) and a thin `package.json` that forwards workspace scripts to the Go toolchain replace them.
- New Go dependencies: `modernc.org/sqlite`, `github.com/golang-jwt/jwt/v5`, `golang.org/x/crypto`. Everything else uses the standard library.
- Removed Node dependencies: all `@nestjs/*`, `prisma`, `@prisma/client`, `bcrypt`, `speakeasy`, `passport-jwt`, `helmet`, `class-validator`, `class-transformer`, and related dev tooling; `pnpm-lock.yaml` changes accordingly.
- `apps/web/vite.config.ts`: the dev proxy targets the Go server and stops rewriting the `/api` prefix. No UI or frontend source changes.
- `docker/Dockerfile`, `docker/docker-compose.yaml` (unchanged interface), `.dockerignore`, and removal of the nginx, supervisord, and entrypoint files.
- `.github/workflows/ci.yml`, `.github/scripts/classify-changes.cjs` and its test: Go setup, Go checks, and Go module files as image-affecting inputs. `release.yml`, `build-images.yml`, and `publish-release.yml` keep their interface.
- Root `package.json` scripts: `build` becomes sequential (web, then API). `README.md`, `README.zh-CN.md`, and `apps/api/.env.example` describe the Go workflow.
- Existing deployments: no configuration or data migration steps. A database first created by the Go server is not guaranteed to open in images older than this change.
