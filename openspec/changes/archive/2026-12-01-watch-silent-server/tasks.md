## 1. Behavior

- [x] 1.1 In `watch.go`, make `subscribe` return the push-liveness interval when the server announces no heartbeats, and remove `silentSteps`; verify with `go build ./...` and `go vet ./...`
- [x] 1.2 In `watch_test.go`, update `TestWatchSilentSession` to expect the reconnect after about `noPushSteps` × floor and a `no push for` reason in the session log; verify it fails on the old code and passes on the new (`go test -race -run 'TestWatchSilentSession|TestWatchReconnects|TestWatchNoPush' .`)

## 2. Docs

- [x] 2.1 Check README.md and README_uk.md for wording that implies a shorter silence cut; edit both together only if needed; verify by reading the "Live state from pushes" sections side by side

## 3. Verification

- [x] 3.1 Run the full gate: `gofmt -l .` (empty), `go vet ./...`, `go build ./...`, `go test -race ./...`, `golangci-lint run ./...`; record results here, and note that no check against the real gateway was done
- [x] 3.2 Check the diff and the change files for personal data (IPs, hosts, times, serials, user ids) before commit

## Verification evidence

- Before the code change, `TestWatchSilentSession` failed: reconnect after ~0.38 s (the old
  18-step bound with a 20 ms floor) and `err="read: ... i/o timeout"`, no `no push for`.
- After: `TestWatchSilentSession`, `TestWatchReconnects` (case "silent server", `heart-beat:20,0`),
  and `TestWatchNoPush` pass under `-race`; reconnect after ~1.2 s (60 steps × 20 ms).
- `gofmt -l .` empty; `go vet ./...`, `go build ./...` clean; `go test -race -count=1 ./...`:
  135 passed in 4 packages; `golangci-lint run ./...`: no issues.
- README.md / README_uk.md: no edit needed; the 10-minute no-push sentence is now accurate for a
  gateway that announces `heart-beat:0,0`, and neither mentions a 3-minute cut.
- Diff and change files hold no IPs, hosts, times of day, serials, or user ids.
- Not done: no check against the real gateway.

## Review summary

`subscribe` returns the push-liveness interval when the server announces no heartbeats, so the
read deadline after `CONNECTED` coincides with the push-liveness bound and a quiet session ends
with `no push for 10m0s`. `silentSteps` is removed. Servers that announce heartbeats keep the
2× interval bound. No exported API or dependency change.

## Workflow follow-up

- `/opsx:archive watch-silent-server`
- Commit, push and tag v0.2.6 only after the user confirms
