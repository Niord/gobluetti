# Tasks

- [x] 1.1 Raise the wait for `CONNECTED` to `30 ×` the heartbeat floor (5 minutes); verify a fake-gateway test that answers `CONNECTED` after more than the old wait keeps the first session and gets its push
- [x] 1.2 Update `README.md` and `README_uk.md` (same facts); verify a side-by-side read
- [x] 1.3 `gofmt -l .`, `go vet ./...`, `go test -race ./...`, `go build ./...`, `golangci-lint run ./...`, `govulncheck ./...`

## Verification evidence

- `TestWatchSlowConnected` (`CONNECTED` after 10 steps of the floor): failed with the 3-step wait
  (5 s timeout, reconnects), passes with 30 steps, one connection.
- `go test -race -count=3 ./...` pass; `gofmt -l .` empty; `go vet`, `go build` pass;
  `golangci-lint run ./...` 0 issues; `govulncheck ./...` no vulnerabilities.
- Real gateway, read-only, with the owner's go-ahead and a fresh token: see design.md
  (`CONNECTED` after 158 s and 86 s; no push for 8.5 minutes after subscribing; `deviceStates`
  powers all `0`). Not checked: `Watch` itself against the real gateway for longer than 10 minutes.

## Review summary

- One constant changed (`connectedSteps` 3 → 30); no new declarations. `TestWatchLog` still covers
  the unanswered case, now after 30 steps.
- Corrects the watch-liveness reading of the outage ("never answered" was a wait cut short).
