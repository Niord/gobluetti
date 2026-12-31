# Tasks

## 1. REST client

- [x] 1.1 Move the "again after refresh" cases of `TestLoginRequired` to a test that expects an
  `*APIError` with the retry's `MsgCode`, no `ErrLoginRequired` and no token in the text; verify it
  fails on the current code
  - All cases fail with the committed `client.go` (`login required: the renewed token was rejected`).
- [x] 1.2 In `client.go`, return a rejected token as `*APIError` from `decodeEnvelope`, recognize
  the four codes in `call`, and wrap the second rejection; verify 1.1 passes
- [x] 1.3 Add internal tests for "Rejection of a fresh token": rejected within 5 minutes (no SSO
  request, one gateway request), recovery with the same token, rejected after 5 minutes, first call
  of a new client; verify the first one fails on the code of 1.2
  - Failed on the code of 1.2: 2 gateway calls and 1 refresh, want 1 and 0.
- [x] 1.4 Record the issue time in `setToken` and refuse to refresh a fresh token in `renew`;
  verify 1.3, `TestRenewalAfterTemporaryFailure` and the concurrent-use test pass
- [x] 1.5 Update the `ErrLoginRequired` comment and, in both READMEs, the token and European
  account notes; verify both READMEs state the same facts

## 2. Websocket

- [x] 2.1 Add a test where the gateway answers several `CONNECT`s with `ERROR` 805 and then accepts
  the renewed token; expect one refresh, one `OnToken` call and growing delays; verify it fails
  with task 1.4 reverted
  - Without the limit of 1.4: 4 refreshes and less than 1 ms between connects, which confirms the loop the proposal inferred from the code.
- [x] 2.2 Change the log line to "token rejected"; verify the existing watch log tests pass

## 3. Checks

- [x] 3.1 Add a CLI test that a twice-rejected token gives no `gobluetti-login` hint; verify it passes
- [x] 3.2 Run `gofmt -l .` (empty), `go vet ./...`, `go build ./...`, `go test -race ./...` and
  `golangci-lint run ./...`; record the results here
  - gofmt empty, vet and build clean, golangci-lint 0 issues, `go test -race ./...` ok in all six packages (Go 1.27.4). The `ble` module passes too.
- [x] 3.3 Run `openspec validate token-rejection-outage --strict`; record the result here
  - Valid.
- [x] 3.4 Review the diff; write the summary here
  - `client.go`: a rejected token travels as `*APIError`, `renew` refuses a token renewed less than 5 minutes ago, `call` wraps the second rejection. `watch.go`: one log line and the doc comment; its backoff path is unchanged. No exported identifier or signature changed. Not checked against a real account.

## Workflow follow-up

- No check against a real account is planned.
- Archive the change after review.
