# Tasks

## 1. Ordering

- [x] 1.1 Order platforms and bindings by the `createdAt` instant through the registered `webtotp_instant` function per design decision 1, keeping each table's tie-break. Verify with store tests that insert integer rows and text rows with earlier instants, one of them in Go's `time.Time.String` format, and assert chronological order, the bindings tie scenario, and the default platform order of a new installation; and that `go test ./internal/store/... ./internal/httpapi/...` passes.

## 2. Request handling

- [x] 2.1 Reject non-empty bodies with a non-JSON content type with 415 per design decision 2. Verify with httpapi tests for the form-encoded logout and rename, a JSON body without a content type, `application/merge-patch+json`, and an empty body without a content type. Rewrite the tests that pin today's behavior (`server_test.go` for `application/vnd.api+json` and the non-JSON body cases, the `text/plain` cases of refresh and logout in `auth_test.go` and of the batch endpoint in `bindings_test.go`), and change `login-text-plain` in the `expectedDiffs` of `contract_test.go` from 400 to 415.
- [x] 2.2 Log canceled requests at debug level without writing a response. Verify with an httpapi test that cancels the request context mid-handler and asserts no `ERROR` log record.

## 3. Maintenance

- [x] 3.1 Deduplicate `isAPIPath`, the default frontend origin, and the key size, and remove `config.LoadFromProcess` and `Timestamp.Value` with their tests; keep the `pattern == ""` branch in `dispatch` per design decision 4. Verify with `go vet ./...`, `go test ./...`, and `grep -rni "func isAPIPath" internal` returning one definition.
- [x] 3.2 Reduce the server locale files to the three translated keys and add the locale test from design decision 5. Verify with `go test ./internal/i18n/... ./internal/httpapi/...`, including the existing tests for the localized 429 and password-change messages.
- [ ] 3.3 Add the fuzz tests from design decision 6 and a README testing note in both languages on running one with `-fuzz`. Verify that `go test ./...` runs the seed corpora and that each fuzz target runs locally for 30 seconds with `-fuzz` without failures; record the commands.

## 4. Lifecycle tests

- [x] 4.1 Add the listener hook and an injectable shutdown timeout, and add the three in-process lifecycle tests from design decision 7; the subprocess tests keep `freePort`. Verify with `go test -race -count=5 ./cmd/webtotp/...`.

## 5. Integration checks and pull request

- [ ] 5.1 Run `make lint`, `make test`, `go test -race ./...`, `make build`, and `openspec validate align-specs-and-backend-maintenance --strict` on the final local head. Verify that all pass and record the head SHA.
- [ ] 5.2 Run `bin/webtotp` on a copy of `testdata/legacy.db` in which one binding's and one platform's `createdAt` are rewritten as text for an earlier instant (all rows of `legacy.db` store integers), and confirm in the browser that bindings and platforms appear in chronological order and that signing in, adding, and deleting work. Record the observations.
- [ ] 5.3 After the user confirms the push, push `fix/align-specs-and-backend-maintenance` based on the verified stable `main`, open a PR with `gh` whose body records the background, scope, base and head SHAs, the evidence from groups 1–5, and remaining limitations. Verify that PR CI `validate` passes on that head.

## Workflow follow-up

- The PR title and body mark the 415 response for non-JSON bodies as a breaking API change, so the generated release notes show it.
- Archive this change after the PR is merged and its merge commit's CI passes.
