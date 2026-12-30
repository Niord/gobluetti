# Tasks

## 1. Timeout

- [x] 1.1 In `client_internal_test.go`, change `TestDefaultAPITimeout` to require 30 s (and keep
  the check that the API and SSO defaults are separate clients); verify it fails on the current
  code with `go test -run TestDefaultAPITimeout .`
- [x] 1.2 In `client.go`, set `apiHTTPClient` to a 30-second timeout and update its comment and
  the `HTTPClient` field comment ("a client with a 30s timeout"); verify 1.1 passes

## 2. Docs

- [x] 2.1 In `README.md` and `README_uk.md`, change "API calls time out after 15 seconds" to 30
  seconds, in the same place in both; add that a command that timed out may still have reached
  the station, so read the state before sending it again. Verify both READMEs say the same.

## 3. Checks

- [x] 3.1 Run `gofmt -l .` (empty), `go vet ./...`, `go build ./...`, `golangci-lint run ./...`
  and `go test -race ./...` (and in `ble/`); record the results here.
  - 2026-12-31:
    - `gofmt -l .` is empty;
    - `go build ./...` and `go vet ./...` pass;
    - `go test -race -count=1 ./...` passes in every package, and in the `ble` module too;
    - `golangci-lint run ./...` reports 0 issues;
    - `go mod tidy -diff` is clean.
  - Red before green: `TestDefaultAPITimeout` failed with "default API client timeout = 15s,
    want 30s" before the change, and passes after it.
  - The first race run took about 41 s per package, `cmd/*` included, so the time went into the
    build. A second run of the root package took the usual time (147 tests, slowest 1.2 s), so no
    test waits for the new default.
- [x] 3.2 Run `openspec validate api-timeout-30s --strict`; record the result here.
  - 2026-12-31: `Change 'api-timeout-30s' is valid`.
- [x] 3.3 Review the diff: only the timeout value, its comments, the test and the READMEs
  changed; write the review summary here.
  - Review summary: four files changed.
    - `client.go`: `apiHTTPClient` is 30 s; its comment cites the slow answers (pybluetti
      `81dc524`, fork CHANGELOG 2.2.0); the `HTTPClient` field comment says 30s.
    - `client_internal_test.go`: the test requires 30 s and still checks that the API and SSO
      default clients are separate.
    - The READMEs say 30 seconds in the same place, and that a command that timed out may still
      have reached the station.
    - No request, retry, exported identifier or dependency changed.
    - Not done: a check against a real account.

## Workflow follow-up

- No check against a real account is planned.
- Archived 2026-12-31; the delta spec is synced into `openspec/specs/cloud-client/spec.md`.
