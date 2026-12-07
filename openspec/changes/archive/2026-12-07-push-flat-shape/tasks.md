# Tasks

## 1. Parse the flat shape

- [x] 1.1 In `push_test.go`, add `TestParseUpdate` cases from the spec: flat serial number only
  (`{"message":"OK","data":{"deviceSn":"SN1"}}`), flat realtime push with type, time, field and
  value, both shapes in one body (nested `SN1` wins), parts not mixed across shapes, and flat body
  whose `data.deviceSn` is a number or empty (no update); verify they fail on the current code
  with `go test -run TestParseUpdate .`
- [x] 1.2 Add a test that moves the `data.message` object of `testdata/push/realtime-main.json`
  into `data` and requires the same `Update` as the nested original (all 79 payload keys); verify
  it fails on the current code
- [x] 1.3 Change `parseUpdate` in `watch.go` to read `deviceSn`, `messageType` and `payload` from
  `data.message` when it is an object with a non-empty string `deviceSn`, and from `data`
  otherwise; update its doc comment to name both shapes, with the upstream source (issue #171,
  PR #219, community fork `models.py` at `8966372`); verify `go test -race ./...` passes,
  existing nested cases included
- [x] 1.4 In `watch_test.go`, add a case where the fake gateway sends a flat-shape `MESSAGE` and
  both `Watch` and `WatchUpdates` report `SN1`; verify with `go test -race -run Watch .`

## 2. Checks

- [x] 2.1 Run `gofmt -l .` (empty), `go vet ./...`, `go build ./...`, `golangci-lint run ./...`
  and `go test -race ./...`; record the results here
  - 2026-12-07: `gofmt -l .` empty; `go vet ./...`, `go build ./...` pass; `go test -race -count=1 ./...`
    pass in every package (root, cmd/*, internal/tokenfile, modbus), `ble` module too;
    `golangci-lint run ./...` 0 issues; `go mod tidy -diff` clean (no dependency change).
  - `go test -fuzz=FuzzParseUpdate -fuzztime=20s .`: about 3.2M executions, no failure, with a flat seed added.
  - Red before green: on the old `parseUpdate` the new flat cases of `TestParseUpdate`,
    `TestParseUpdateFlatShape` (both fixtures) and `TestWatchSession` (callbacks `[SN1 SN2 ...]`
    without `SN3`, deadline exceeded after 5 s) fail; with the change they pass.
  - 1.4 note: `Watch` is `WatchUpdates` with the serial number only (`watch.go`), so the one
    session test exercises both; the flat serial number is `SN3` there, since `SN1` and `SN2` are
    the existing nested messages.
- [x] 2.2 Run `openspec validate push-flat-shape --strict`; record the result here
  - 2026-12-07: `Change 'push-flat-shape' is valid`.
- [x] 2.3 Review the diff: no secrets or real serial numbers, nested-shape behavior unchanged,
  deviation from `f2733a4` noted in `design.md`; write the review summary here
  - Review summary: the change is confined to `parseUpdate` (one shape chosen per body, nested
    first) and tests. Every existing nested case passes unchanged; the one existing case that
    changed is "old flat shape", now "flat serial number only" with an update, as the spec
    requires (the earlier exclusion is recorded in `design.md`). No exported API, frame, request
    or dependency changes. Test bodies use `SN1`-`SN3` only; no tokens, accounts or real serial
    numbers. The deviation from `f2733a4` and the source (issue #171, PR #219, fork `8966372`)
    are in `design.md` and the `parseUpdate` doc comment. Not done: a check against a real
    flat-shape account (none available; see the follow-up below).

## Workflow follow-up

- No check against a real account is planned; if the user wants one, it is a read-only `watch`
  run on a flat-shape account, done together with the user and reported as such.
- Archived 2026-12-07; the delta spec is synced into `openspec/specs/cloud-watch/spec.md`.
