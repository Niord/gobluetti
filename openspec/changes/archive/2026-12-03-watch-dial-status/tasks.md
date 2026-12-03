# Tasks

## 1. Tests first

- [x] 1.1 In `watch_test.go`, add a test where the fake gateway answers the upgrade with `503 Service Unavailable` and a body; with a `Client.Logger` set, expect a session line whose reason contains `HTTP 503 Service Unavailable`, not the body, `connected` false, and a second attempt; verify it fails on the current code (`go test -race -run TestWatchRejectedUpgrade .`)
- [x] 1.2 Add a test where the gateway closes the connection mid status line; expect the session to end with a dial error that has no `HTTP` code and `Watch` to try again

## 2. Behavior

- [x] 2.1 In `watch.go`, make `dialWatch` dial TCP/TLS itself, wrap the connection to capture the first response line (capped at 128 bytes), run `websocket.NewClient`, and on `ErrBadStatus` return `websocket upgrade rejected: HTTP <code> <phrase>` wrapping `ErrBadStatus`; keep the 30 s dial timeout and cancellation via the connection deadline; verify with `go build ./...` and the tests from 1.x
- [x] 2.2 Add a test that cancelling the context while the gateway holds the upgrade unanswered ends the dial promptly (`go test -race -run 'TestWatch' .`)

## 3. Verification

- [x] 3.1 Run the full gate: `gofmt -l .` (empty), `go vet ./...`, `go build ./...`, `go test -race ./...`, `golangci-lint run ./...`; record results here, and note that no check against the real gateway was done
- [x] 3.2 Check the diff and the change files for personal data (IPs, hosts, times, serials, user ids) before commit

## Workflow follow-up

- Archive the change, commit, tag the next patch release (`v0.2.7`) after the user's go-ahead.

## Verification evidence

- Before the code change, `TestWatchRejectedUpgrade` failed: the session line read
  `err="dial: websocket.Dial ws://…/websocket: bad status"`, no status code.
- After: the reason is `dial: websocket upgrade rejected: HTTP 503 Service Unavailable: bad status`,
  `connected=false`, the second attempt subscribes; the fake gateway's body (`maintenance page`)
  is not in the log. `TestWatchTruncatedStatusLine` (status line cut at `HTTP/1.1 50`) keeps the
  plain dial error and retries; `TestWatchCancelDuringUpgrade` returns `context.Canceled` at once
  while the gateway holds the upgrade unanswered. The two guard tests pass on the old code too.
- `gofmt -l .` empty; `go vet ./...`, `go build ./...` clean; `golangci-lint run ./...`: 0 issues;
  `go test -race -count=1 ./...` passes in the root module and in `ble`.
- The tests run over `ws://`. The `wss://` branch uses `tls.Dialer` with the default config, as
  `x/net/websocket` does; it was not exercised by a test.
- Diff and change files hold no IPs other than 127.0.0.1, no hosts, serials, or user ids.
- Not done: no check against the real gateway.

## Review summary

`dialWatch` now dials TCP/TLS itself and runs `websocket.NewClient` over a connection wrapper that
keeps the first response line (at most 128 bytes). A refused upgrade becomes
`websocket upgrade rejected: HTTP <code> <phrase>` wrapping `websocket.ErrBadStatus`; other
failures keep the library's `websocket.Dial <url>: …` text. The 30 s dial timeout and context
cancellation reach the handshake through `context.AfterFunc` setting the connection deadline.
No new dependency, no exported API change, reconnect behavior unchanged.
