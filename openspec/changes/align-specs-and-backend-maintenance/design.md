# Design

## Context

See `proposal.md` for the motivation and the specs in this change for the required behavior. Facts that shape the approach:

- `ListPlatforms` orders by `"createdAt" DESC, rowid ASC` and `ListBindings` by `b."createdAt" DESC, b.rowid DESC`. SQLite sorts TEXT above INTEGER in descending order, so a text timestamp is always listed first. The store already parses text timestamps when reading (`internal/store/timestamp.go`), including Go's `time.Time.String` format (`2006-01-02 15:04:05.999999999 -0700 MST`), which SQLite's `julianday()` cannot parse. The driver is `modernc.org/sqlite`, which can register deterministic Go scalar functions.
- `readJSONBody` returns an empty body when `Content-Type` is not JSON, so routes with optional fields succeed without doing anything. `isJSONContentType` accepts only `application/json`, so `application/vnd.api+json` is treated as no body; `server_test.go` asserts that. Only the handlers that call `readJSONBody` read a body.
- `writeError` logs every unexpected error at `ERROR` and writes a 500, including `context.Canceled` from a client that went away and the failed commit that follows it.
- `isAPIPath` exists in both `internal/httpapi/server.go` and `internal/webui/webui.go`. The default frontend origin is defined in `config` and `httpapi`, and the key size in `config` and `secretbox`.
- `internal/i18n/locales/*.json` hold 30 messages per language. The code translates three keys in four places: `auth.invalid_credentials` and `auth.too_many_attempts` in login, and `auth.invalid_token` in refresh and in a password change whose session ended during the request. Tests pin the 429 and password-change texts.
- `cmd/webtotp` tests build the executable and start it as a subprocess, so a Go-level hook in `run` cannot reach them, and `-race` does not instrument the subprocess. `TestGracefulShutdown` covers idle shutdown on `SIGTERM` and `SIGINT`, and `TestHelpListsBothUsages` covers `--help`. `freePort` tries ports from a random start in 20000–31999, outside the ephemeral range, but still closes its probe listener before the server binds the port.
- The request context carries no deadline; the server's timeouts apply per connection.
- `shutdownTimeout` is 8 seconds; `serve` returns `exitFailure` when `Shutdown` times out.

## Goals / Non-Goals

**Goals:**

- Every requirement in the main specs that this change touches can be verified against the code as written.
- Parsers that read untrusted input are exercised beyond their example tests.

**Non-Goals:**

- Changing stored data, or requirement areas owned by the other open changes.

## Decisions

### 1. Order by the instant, not the stored value

The store registers a deterministic scalar function `webtotp_instant(x)` with the driver once per process. It returns Unix milliseconds for integer and real values and, for text, uses the same parser as the reader, so ordering and reading accept exactly the same formats. Both list queries order by `webtotp_instant(x."createdAt") DESC`, followed by the existing rowid tie-break for each table; the clause is defined once in Go as a helper that takes the table alias. A value the parser rejects yields `NULL` and sorts last; the reader rejects such rows anyway.

Alternative: an SQL `CASE` expression with `julianday()`. Rejected because `julianday()` cannot parse the Go `time.Time.String` format that the reader accepts, so those rows would sort last while being read correctly.

The tables hold at most thousands of rows per user, so the loss of index use for ordering is acceptable; `EXPLAIN QUERY PLAN` is recorded in the commit message for reference.

Alternative: a migration that converts text timestamps to integers. Rejected; it rewrites rows that v1.1.0 created, which the data-compatibility requirement avoids.

### 2. Content type check

`readJSONBody` reads up to one byte when the content type is not JSON. If the body is empty, it behaves as today; otherwise it returns `errUnsupportedMediaType`, mapped to 415 with the standard error body. JSON is `application/json` or any `application/*+json`, with parameters ignored; accepting `+json` changes today's behavior, where such a body is ignored. The check runs before any route logic, so nothing changes in stored data. It applies to the routes that read a JSON body; routes that read no body ignore it as before, and the spec says so.

### 3. Canceled requests

`writeError` checks `errors.Is(err, context.Canceled)`: it logs at `DEBUG` with method and path and returns without writing. Other errors, including `context.DeadlineExceeded` from any future per-request timeout, are still logged as errors.

### 4. Shared helpers and dead code

A small `internal/pathutil` (or an exported helper in `httpapi` used by `webui`) provides `IsAPIPath`; the default frontend origin lives only in `config`; `secretbox.KeySize` is the single key-size constant and `config` uses it. `config.LoadFromProcess` and its test and `Timestamp.Value` are removed. The `pattern == ""` branch in `dispatch` stays: a path such as `/api%2Fplatforms` decodes to a path under `/api`, but `ServeMux` matches the escaped path, finds no pattern, and would otherwise answer with its plain-text 404 instead of the JSON one, as `TestEncodedSlashInFirstSegmentIsJSON404` asserts.

### 5. Server locales

The locale files keep `auth.invalid_credentials`, `auth.too_many_attempts`, and `auth.invalid_token` only. A test in `internal/i18n` fails when a locale file contains a key that no Go source references through `Translate`, or when the languages' key sets differ.

### 6. Fuzz tests

Native Go fuzz tests (`func FuzzX(f *testing.F)`) for `config` `.env` parsing, `parseJSONBody`, the query unescaping and UTF-8 repair, `totp.Decode`, `i18n.Negotiate`, `bearerToken`, and the `X-Forwarded-For` parsing in `internal/httpapi/clientaddr.go`. Each asserts properties that must hold for any input: no panic, valid UTF-8 output where promised, round trips where they exist, and agreement with the example tests' expectations on their seeds. `go test` runs the seed corpora; CI does not run open-ended fuzzing. README's testing section shows how to run one locally with `-fuzz`.

### 7. Lifecycle tests without port races

The new lifecycle tests call `run` in the test process. An unexported hook lets them supply the `net.Listener`, and the shutdown timeout is injectable; production code keeps listening on `:PORT`. Cancelling the context stands in for the signal, whose handling the existing subprocess test `TestGracefulShutdown` already covers. The tests cover an in-flight request that finishes during shutdown (exit 0), one that outlasts the timeout (exit 1 and an error log), and the server stopping unexpectedly (exit 1). Running in the test process, they are instrumented by `go test -race`. The existing subprocess tests keep `freePort`.

## Risks / Trade-offs

- [415 breaks a client that posts JSON without a content type] → The bundled web app and the CI smoke test send the header; the PR marks the change as breaking, so the generated release notes show it.
- [Ordering by an expression is slower on large tables] → Per-user lists are small; the platform catalog is shared but small.
- [Fuzz tests found nothing yet] → The seed corpora guard regressions; open-ended runs are a local tool.
