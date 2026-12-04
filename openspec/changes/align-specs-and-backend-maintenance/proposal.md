## Why

The main specs and the backend have drifted apart in ways the other changes do not cover:

- **Ordering.** Rows whose `createdAt` is stored as text sort before every integer row, because SQLite orders TEXT above INTEGER in descending order. "Newest to oldest" is therefore violated for databases that contain such rows. The tie-break for equal timestamps is unspecified, and platforms and bindings use opposite rules.
- **Non-JSON bodies.** A body with a non-JSON content type is silently treated as empty. A form-encoded logout returns 200 without signing out, and a form-encoded rename returns 200 without renaming.
- **Spec wording.** The spec says all login and refresh errors are localized, but only three messages are: invalid credentials and too many attempts on login, and the invalid token, which refresh returns and a password change returns when its session ended during the request. It says shutdown always exits 0, but a shutdown that times out exits 1 by design. "Earlier releases" in the database requirements now has two meanings (v1.1.0 and v1.2.0).
- **Backend maintenance.**
  - A client that disconnects mid-request is logged as an `ERROR` and answered with a 500 nobody receives.
  - Constants and helpers are duplicated between packages, and dead code remains.
  - The server locale files hold dozens of messages that the code never uses.
  - The hand-written parsers for `.env`, JSON bodies, query strings, Base32, `Accept-Language`, `Authorization`, and `X-Forwarded-For` have no fuzz tests.
  - Shutdown with in-flight requests, the timeout exit status, and an unexpected server exit are untested; idle shutdown and `--help` are covered since PR #17. The subprocess tests still close their probe listener before the server binds the port, so another process can take it.

## What Changes

- Lists order by the instant of `createdAt` whatever its storage type. Ties keep the current rules, now written down: platforms in insertion order, bindings with the most recently inserted first.
- **BREAKING (API)**: a request to a route that reads a JSON body, with a non-empty body whose `Content-Type` is not JSON, is rejected with 415 instead of being treated as empty. `application/*+json` media types, which are treated as no body today, are accepted as JSON.
- Specs: the error-language requirement is narrowed to the three localized messages, the compatibility requirement names the non-JSON body as an exception, the graceful-shutdown requirement includes the timeout exit status, and database requirements name v1.1.0 explicitly.
- A canceled request is logged at debug level and gets no response body.
- Shared helpers and constants are deduplicated, and dead code is removed: `config.LoadFromProcess`, `Timestamp.Value`, and the unreachable branch in `dispatch`.
- Unused server locale entries are removed, and a test keeps the locale files limited to keys the code uses.
- Go fuzz tests are added for the hand-written parsers, with their seed corpora run by `go test`.
- Tests are added for shutdown with in-flight requests, the timeout exit status, and an unexpected server exit. They call `run` in the test process with a listener they own, so no port is probed and `-race` covers the server code; the existing subprocess tests keep the probed port for signal handling.

## Non-goals

- Spec items owned by other changes: tokens, headers, and web delivery (`harden-authentication-and-secrets`, merged in PR #17); search wildcards and secrets (`validate-secrets-and-protect-platforms`); release titles and concurrency (`harden-release-pipeline`); batch codes (`fix-web-session-and-code-refresh`).
- Converting text timestamps in stored rows. Rows are read correctly in place.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `api-conventions`: non-JSON request bodies are rejected, which the compatibility requirement lists as an exception; the localized error messages are listed exactly.
- `data-persistence`: ordering across storage types and ties; v1.1.0 named in database location and record formats.
- `platform-catalog`: platform list order for equal creation times and text timestamps.
- `server-runtime`: graceful shutdown exit status when in-flight requests outlast the timeout.

## Impact

- **Code**: `internal/store` (ordering through a registered SQL function), `internal/httpapi` (`decode.go`, `errors.go`, dead code, and the tests that pin today's handling of non-JSON bodies), `internal/webui` and `internal/httpapi` (shared path helper), `internal/config` and `internal/secretbox` (shared key size), `internal/i18n/locales/*`, `cmd/webtotp` (test hooks), and new `*_fuzz_test.go` files.
- **API clients**: clients that post form-encoded bodies get 415. The bundled web app sends JSON.
- **Order**: third of the planned changes, after `secure-container-deployment` and `harden-release-pipeline`. `secure-container-deployment` also edits `cmd/webtotp/run.go`, its usage text, and its tests; this change rebases on it. `validate-secrets-and-protect-platforms` follows and modifies "Requests that succeeded in earlier releases keep succeeding" again, keeping the non-JSON exception added here. `improve-web-feedback-i18n-and-accessibility` relies on the three localized messages listed here.
