# Tasks

## 1. Session logging

- [x] 1.1 Add `Client.Logger *slog.Logger`; make `watchSession` return why the session ended; log one `Info` line per ended session (reason, connected, pushes, retry delay) and a `Warn` line before a token renewal after an authentication `ERROR`; verify a test with a fake gateway reads the log lines for an unanswered `CONNECT` and that no line holds the token or `user-name`
- [x] 1.2 `gobluetti watch` sets a text logger on stderr; verify `go build ./...` and the CLI tests

## 2. Push liveness

- [x] 2.1 Drop a connected session that gets no `MESSAGE` frame for `60 ×` the heartbeat floor (10 minutes); verify a fake-gateway test whose first session sends heartbeats but no `MESSAGE` is dropped after about that time and the second session's push arrives
- [x] 2.2 Verify the existing silent-session, keep-alive, backoff, and auth tests pass unchanged

## 3. Docs

- [x] 3.1 Document `Logger` and the 10-minute rule in doc comments, `README.md`, and `README_uk.md` (same sections and facts); verify `go doc` output and a side-by-side read of both READMEs

## 4. Verification

- [x] 4.1 `gofmt -l .`, `go vet ./...`, `go test -race ./...`, `go build ./...`, `golangci-lint run ./...`, `govulncheck ./...`
- [x] 4.2 Record the real-gateway check from design.md, and that no check with a valid token was done

## Verification evidence

- `go test -race -count=1 ./...`: all packages pass. New tests: `TestWatchNoPush` (heartbeats every
  10 ms, no `MESSAGE`: reconnect after about `60 ×` the floor, then the second session's push
  arrives), `TestWatchLog` (unanswered `CONNECT`: one `INFO` line with `no CONNECTED`,
  `connected=false`, `pushes=0`, `retry_in`; no token or `user-name` in the log),
  `TestWatchLogAuthRenewal` (`WARN` line with msgCode 805, no token). Every existing watch test
  passes unchanged. `go test -race -count=5 -run Watch .`: 80 passed.
- Mutation: with `noPushSteps` raised to 6000, `TestWatchNoPush` fails (no reconnect, no push).
- `gofmt -l .` empty; `go vet ./...`, `go build ./...` pass; `golangci-lint run ./...`: 0 issues;
  `govulncheck ./...`: no vulnerabilities.
- Real gateway, read-only, with the owner's go-ahead (2026-11-30 23:50 – 2026-12-01 00:04 Kyiv):
  raw STOMP `CONNECT` got no frame in 6 minutes and in 3 × 40 seconds with the local token, and
  in 40 seconds with a made-up token. REST with the local token: msgCode 800/805, then SSO
  `invalid_grant`; no token was rotated or saved. No `deviceStates` read was possible (no valid
  token, no serial number from a push). No check with a valid token was done.

## Review summary

- Requirements "Push liveness" and "Session log" each have a fake-gateway test; the reconnect,
  heartbeat, and authentication requirements keep their tests unchanged.
- The wait for `CONNECTED` is still 30 seconds (`connectedSteps × 10 s`); the dial timeout stays
  `connectTimeout`. Expressing it in heartbeat steps lets the unanswered-`CONNECT` test run fast.
- `watchSession` now returns why it ended; the authentication case is `errWatchAuth`, replacing
  the `authFailed` flag. The old "session errors are dropped" shortcut is gone.
- Added package-level declarations: `Client.Logger` (exported field), `errWatchAuth`
  (`watchSession` returns it, `WatchUpdates` matches it), constants `connectedSteps`, `noPushSteps`.
- Deviation from upstream: upstream has no liveness rule and no logging hook; both are additions.
