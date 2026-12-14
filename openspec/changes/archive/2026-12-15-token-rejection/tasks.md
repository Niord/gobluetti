# Tasks

## 1. Rejection codes 801 and 803 (REST)

- [x] 1.1 In `client_test.go`, extend `TestExpiredTokenRenewed` (or add a table) to cover msgCode
  801 and 803 alongside 800 and 805: the call is retried once with the new token and the token
  callback gets it. Add a case where 805 is followed by 803 after the refresh and the call returns
  `ErrLoginRequired`. Verify that the new cases fail on the current code with
  `go test -run 'TestExpiredTokenRenewed|TestLoginRequired' .`
- [x] 1.2 Add a `Set` test: the gateway answers 803, then 0 after the refresh. Require that the
  fulfillment body arrives exactly twice, the second time with the new token. Verify that it fails
  on the current code.
- [x] 1.3 In `client.go`, replace the 800/805 pair with one unexported set {800, 801, 803, 805},
  used by `decodeEnvelope` and by the "rejected again" check in `call`. Update the doc comments of
  `call`, `send`, `decodeEnvelope` and `freshToken` that name 800 or 805, citing the source (fork
  `coordinator.py` `AUTH_ERROR_CODES`, commit `0274050`). Verify that 1.1 and 1.2 pass and that
  `TestOtherMsgCodeNotRenewed` still passes.

## 2. Refused vs temporary renewal failure (REST)

- [x] 2.1 In `client_test.go`, add table cases for the SSO refresh answer after a msgCode 805:
  - HTTP 400 `invalid_grant`, 401 and 403 give `ErrLoginRequired` with `*OAuthError` in the chain;
  - HTTP 408, 429, 500 and 503, an unreachable SSO (closed server), and a 2xx body without
    `access_token` give an error that does not match `ErrLoginRequired`, with the cause reachable
    (`*OAuthError` with that status where there is one);
  - a token without a refresh token gives `ErrLoginRequired`, and SSO gets no request.

  Verify that the temporary cases fail on the current code.
- [x] 2.2 Add a test: the first call hits 805 while SSO answers 503, and a second call hits 805
  after SSO recovers. The second call refreshes, retries and succeeds. Verify that it passes.
- [x] 2.3 In `client.go` `renew`:
  - return `ErrLoginRequired` without a request when the token has no refresh token;
  - wrap the error in `ErrLoginRequired` only for an `*OAuthError` with a 4xx status other than
    408 and 429;
  - otherwise return `gobluetti: renew token: %w`;
  - keep the done-context case as it is.

  Update the `ErrLoginRequired` doc comment to say when it is returned. Verify that 2.1, 2.2 and
  `TestConcurrentRenewal` pass under `-race`, and that no error message contains a token
  (existing leak test).

## 3. Watch

- [x] 3.1 In `watch_test.go`, extend `TestWatchAuthError` with `ERROR` msgCode 801 and 803 (the
  client refreshes and reconnects with the new token). Add a case where SSO answers the first
  refresh with 503 and the second with a token: `WatchUpdates` does not return, reconnects after
  the backoff, refreshes, and the next session subscribes with the new token. Verify that the new
  cases fail on the current code.
- [x] 3.2 In `TestWatchLogAuthRenewal` or a new test, require one `Warn` line for the temporary
  failure, with no access token, refresh token, `user-name` or `destination`. Verify that it fails
  on the current code.
- [x] 3.3 In `watch.go`:
  - add 801 and 803 to `isAuthError`;
  - in `WatchUpdates`, return the `renew` error only when it matches `ErrLoginRequired` (or ctx is
    done);
  - otherwise log `gobluetti: watch: token renewal failed` at `Warn` with `err` and continue
    through the normal session-ended path (session log line, backoff).

  Update the `WatchUpdates` doc comment. Verify that 3.1 and 3.2 pass, and that every watch test
  passes under `go test -race -run Watch .`

## 4. Docs

- [x] 4.1 In `README.md` and `README_uk.md` (same section, same facts), say that `ErrLoginRequired`
  comes only when the refresh token is missing or refused. Any other renewal failure is temporary:
  the call fails with the cause, and `WatchUpdates` keeps retrying. Verify that both READMEs
  changed in the same place.
- [x] 4.2 Check `cmd/gobluetti/main.go`: "run gobluetti-login" stays tied to `ErrLoginRequired`,
  and a temporary failure prints as an ordinary error. Verify by reading the code; no code change
  is expected.

## 5. Checks

- [x] 5.1 Run `gofmt -l .` (empty), `go vet ./...`, `go build ./...`, `golangci-lint run ./...`,
  `go test -race ./...` (and in `ble/`) and `go mod tidy -diff`; record the results here,
  including the red-before-green notes from groups 1-3.
  - 2026-12-14, after the last edit:
    - `gofmt -l .` is empty;
    - `go build ./...` and `go vet ./...` pass;
    - `go test -race -count=1 ./...` passes in every package (root, cmd/*, internal/tokenfile,
      modbus), and in the `ble` module too;
    - `golangci-lint run ./...` reports 0 issues;
    - `go mod tidy -diff` is clean (no dependency change);
    - `go fix -diff ./...` is empty.
  - The error-handling and doc-comment check scripts of golang-skills find nothing.
  - The new tests ran (`-v`: 18 PASS lines for `TestRenewalFailure` and `TestWatchAuthError` with
    their subtests).
  - Red before green, each run on the code before its group's change:
    - Group 1: `TestExpiredTokenRenewed` 801/803 got `*APIError`. `TestLoginRequired` "803 again",
      "805 then 803" and "801 then 800" got `*APIError` instead of `ErrLoginRequired`.
      `TestSetRetriedAfterRejectedToken` got `msgCode 803`.
    - Group 2: `TestRenewalFailure` 408, 429, 500, 503, "2xx without access_token" and
      "unreachable" matched `ErrLoginRequired`. `TestRenewalAfterTemporaryFailure` got
      `login required: oauth: HTTP 503`. The "no refresh token" case already held: `Auth.Refresh`
      sends no request then.
    - Group 3: `TestWatchAuthError` 801/803 reconnected with `old` until the deadline, and "sign-in
      server unavailable" returned `renew token: oauth: HTTP 503`. `TestWatchLogRenewalFailure`
      returned the same error.
  - To make `fakeSSO` change its answer between requests, `auth_test.go` now reads status and body
    under the mutex. This is test code only.
- [x] 5.2 Run `openspec validate token-rejection --strict`; record the result here.
  - 2026-12-14: `Change 'token-rejection' is valid`.
- [x] 5.3 Review the diff: no tokens or real serial numbers in tests or logs; no exported
  identifier or signature changes; the deviation from `f2733a4` is in `design.md`. Write the review
  summary here.
  - Review summary:
    - `client.go`:
      - two unexported msgCode constants (801, 803) next to 800 and 805;
      - `decodeEnvelope` treats all four as a rejected token;
      - `renew` returns `ErrLoginRequired` only for a missing refresh token or an `*OAuthError`
        with a 4xx other than 408 and 429, and otherwise `gobluetti: renew token: %w`;
      - doc comments of `ErrLoginRequired` and `Client.Logger` updated.
    - `watch.go`:
      - `isAuthError` adds 801 and 803;
      - `WatchUpdates` returns only `ErrLoginRequired` or a context error from a renewal, and
        otherwise logs `gobluetti: watch: token renewal failed` at Warn and goes through the
        normal backoff;
      - the doc comment is updated.
    - The READMEs say the same thing in the same place.
    - No exported identifier, signature, request, frame or dependency changed. No package-level
      declarations were added besides the two constants.
    - Tests use made-up tokens (`old`, `new`, `acc-secret`, `ref-secret`, `secret-*`) and `SN1`.
      They check that no error and no log line contains a token, `user-name` or `destination`.
    - The deviation from `f2733a4`, with sources (fork `0274050`, `b772c8b`, `cloud_retry.py`),
      is in `design.md` and in the code comments.
    - Not done: a check against a real account.

## Workflow follow-up

- No check against a real account is planned. 801 and 803 come from the community fork's
  observations. If the user wants a live check, it is done together with the user and reported as
  such.
- Archived 2026-12-15; the delta specs are synced into `openspec/specs/cloud-client/spec.md` and
  `openspec/specs/cloud-watch/spec.md`.
