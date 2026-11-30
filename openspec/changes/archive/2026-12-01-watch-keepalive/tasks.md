# Tasks

- [x] 1.1 Start the heartbeat sender right after `CONNECT` is sent, every heartbeat floor (10 s); remove it from `subscribe` and drop `keepAliveSteps`; verify a fake-gateway test that sees newlines before it answers `CONNECTED`, and update `TestWatchKeepAlive` to the new interval
- [x] 1.2 Update `README.md` and `README_uk.md` (same facts)
- [x] 1.3 `gofmt -l .`, `go vet ./...`, `go test -race ./...`, `go build ./...`, `golangci-lint run ./...`, `govulncheck ./...`
- [x] 1.4 Run `gobluetti watch` from this commit against the real gateway for at least 5 minutes, with the owner's go-ahead; record whether sessions outlive 60 s

## Verification evidence

- `TestWatchKeepAlive` (rewritten): two newlines before `CONNECTED` and two after
  `heart-beat:0,0`, each about one step apart. Against the v0.2.3 `watch.go` it fails
  (`before CONNECTED: got "", EOF`); with this change it passes.
- `go test -race -count=3 ./...` pass; `gofmt -l .` empty; `go vet`, `go build` pass;
  `golangci-lint run ./...` 0 issues; `govulncheck ./...` no vulnerabilities.
- Probes (a)–(c): see design.md.
- `gobluetti watch` built from this tree, real gateway, 2026-12-01 01:08:25–01:15:26 Kyiv, owner's
  go-ahead: session 1 ended `no CONNECTED: EOF` 71 s after the dial, with heartbeats running;
  session 2 lived from 01:09:37 to 01:14:54 (more than 5 minutes), reached `CONNECTED`, and ended
  by the 3-minute silence rule (`i/o timeout`, no frame from the gateway). No push in either. The
  71 s EOF does not match the 60 s idle cut and did not happen in the probes; its cause is unknown.

## Review summary

- The heartbeat sender moved from `subscribe` to right after `CONNECT`; `subscribe` lost its
  `ctx` and `wg` parameters; `keepAliveSteps` removed. No new declarations.
- Concurrent `Send` from the heartbeat goroutine and the read loop (SUBSCRIBE) is safe:
  `x/net/websocket` serialises writes on a `Conn`.
- With the gateway's `heart-beat:0,0` the 3-minute silence rule still ends each pushless session
  first; the 10-minute push rule matters only when the gateway sends frames without pushes.
