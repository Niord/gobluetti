# Proposal

## Why

`ErrLoginRequired` tells a caller to ask the user to log in again, so it must mean exactly that.
Two gaps break this today:

- **Rejected tokens we do not recognise.** The gateways answer a token they reject with HTTP 200
  and a `msgCode`: 801 for a missing token and 803 for a token that fails verification, as well as
  800 and 805. Both codes were checked on `gw` and `gwde` by the community fork
  (bluetti-community/bluetti-home-assistant, commit `0274050`, released in 2.1.0). We renew only on
  800 and 805, so an 801 or 803 reaches the caller as a plain `*APIError`. The client does not
  renew the token and does not report `ErrLoginRequired`, and every later call sends the same dead
  token.
- **Temporary SSO failures reported as "log in again".** When a renewal fails, `renew` wraps every
  error in `ErrLoginRequired`, including a network error, a timeout, HTTP 429 and HTTP 5xx from the
  sign-in server. A short SSO outage therefore makes callers ask the user for a new login, and
  `WatchUpdates` returns for good, although the refresh token is still valid. The community fork
  made the same distinction on 2026-12-08 (commit `b772c8b`): only a 4xx other than 429 on the
  refresh means a new sign-in, and 429 and 5xx are retried.

## What Changes

- The REST client treats `msgCode` 801 and 803 like 800 and 805: it renews the token and retries
  the call once. If the retry gets any of the four codes again, the call returns `ErrLoginRequired`.
- `Watch`/`WatchUpdates` treat a STOMP `ERROR` with `msgCode` 801 or 803 like the existing
  authentication codes.
- A failed renewal returns `ErrLoginRequired` only in two cases: the token has no refresh token,
  or SSO refused the refresh with an HTTP 4xx other than 408 and 429.
- Any other renewal failure is temporary: a network error, a timeout, HTTP 408, 429 or 5xx, or an
  unreadable 2xx answer. A REST call then returns an error that does not match `ErrLoginRequired`
  and that keeps the cause in its chain. `Watch`/`WatchUpdates` log it at `Warn`, wait out the
  reconnect delay and connect again, instead of returning.
- The READMEs say when `ErrLoginRequired` is returned and that other renewal errors are temporary.
- Nothing else changes. No new request, endpoint or exported identifier is added, and no
  signature changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cloud-client`: "Expired token recovery" adds 801 and 803. "Send a command" names the four codes
  that allow its single retry. A new requirement, "Renewal failure", separates a refused renewal
  (`ErrLoginRequired`) from a temporary one.
- `cloud-watch`: "Authentication errors" adds 801 and 803 and keeps watching after a temporary
  renewal failure. "Watch lifecycle" no longer returns on such a failure.

## Impact

- Code: `client.go` (`renew`, `decodeEnvelope`, the msgCode constants), `watch.go`
  (`WatchUpdates` loop, `isAuthError`), and tests in `client_test.go` and `watch_test.go`.
- API: no identifier or signature changes. What changes is when an error matches
  `ErrLoginRequired`:
  - Callers that get 801 or 803 now see a renewal and a retried call, or `ErrLoginRequired`,
    instead of an `*APIError`.
  - Callers that hit a temporary SSO failure now get a non-login error from REST calls, and
    `WatchUpdates` keeps running instead of returning.
- CLI: `cmd/gobluetti` still says "run gobluetti-login" only for `ErrLoginRequired`. A temporary
  failure prints as an ordinary error.
- Upstream: deviates from the pinned commit `f2733a4` and follows the community fork. The reasons
  are recorded in `design.md`.
- Dependencies: none.
