# Design

## Context

Today (`client.go`):

- `decodeEnvelope` reports msgCode 800 and 805 as "expired". `call` then runs `renew` and retries
  once. Every other non-zero msgCode becomes `*APIError`.
- `renew` wraps any `Auth.Refresh` error in `ErrLoginRequired`, except a done context.
- `Auth.Refresh` returns one of the following:
  - a plain error when the token has no refresh token;
  - `*OAuthError` with `StatusCode` for any non-2xx answer, whether or not the body is OAuth2 JSON;
  - a wrapped transport error (DNS, connect, timeout);
  - a plain error for a 2xx answer that is too large, not JSON, or has no `access_token`.
- `WatchUpdates` (`watch.go`) calls `renew` after an authentication `ERROR` (`isAuthError`: 400,
  403, 600, 800, 805) and returns whatever error `renew` gives.

Sources:

- The meaning of 801 and 803: bluetti-community/bluetti-home-assistant, `coordinator.py`
  `AUTH_ERROR_CODES` and commit `0274050` (2.1.0). There, both codes come with HTTP 200 on `gw` and
  `gwde`: 801 for no token, 803 for a token that fails verification.
- The refused vs temporary split: the same fork, commit `b772c8b` (a 4xx other than 429 means a new
  sign-in) and `cloud_retry.py` `is_transient_failure` (5xx, 408 and 429 are temporary).
- The pinned upstream `f2733a4` renews on `TOKEN_REJECTED_CODES` = {800, 805} (`const.py`, used in
  `api/bluetti.py`). Any refresh failure there sends the "sign in again" notification
  (`oauth.py` `_async_refresh_and_reload`): the behavior we have today.

## Goals / Non-Goals

**Goals:**
- `ErrLoginRequired` means "the stored login is dead" and nothing else.
- A token the gateway rejects with any of the four known codes is renewed.

**Non-Goals:**
- Retrying a REST call after a temporary SSO failure. The call fails, and the caller decides when
  to try again, as it does for a gateway 502 today.
- Throttling refresh attempts during an SSO outage beyond what the watch backoff gives.
- The European data center. A repeated 805 after a successful refresh can mean that the account
  is held by `gwde.bluettipower.com`, and that stays `ErrLoginRequired` here. Telling the two
  apart is a separate change.
- A websocket that never answers `CONNECT` because its token is rejected (no `ERROR` frame). This
  change only covers rejections the server reports.

## Decisions

1. **Classify in `renew`, not in `Auth`.** `renew` decides whether a failure means "log in again":
   - It wraps the error in `ErrLoginRequired` only when the token has no refresh token (checked
     before any request), or when the error chain holds an `*OAuthError` with a 4xx status other
     than 408 and 429.
   - Any other error is returned as `fmt.Errorf("gobluetti: renew token: %w", err)`, so
     `*OAuthError` and transport errors stay reachable.
   - `Auth.Refresh` and `OAuthError` are unchanged, so `Auth` callers see no difference.

   Alternative: a new exported sentinel such as `ErrTemporary`. Rejected: it adds API that callers
   do not need. "Not `ErrLoginRequired`" is the signal, and the cause stays in the chain for
   anyone who wants it.
2. **An unreadable 2xx counts as temporary.** A 2xx answer without a usable token says nothing
   about the refresh token, so asking the user to log in would be a guess. It is treated like a
   5xx.
3. **401 and 403 from SSO are refusals.** They fall under "4xx other than 408 and 429", as in the
   fork. The fork lists 408 as temporary in `cloud_retry.py`, and we follow it.
4. **One set of rejection codes.** One unexported set (800, 801, 803, 805) drives both the "expired"
   result of `decodeEnvelope` and the "rejected again after refresh" check. `isAuthError` adds the
   same 801 and 803 to its websocket list (400, 403, 600, 800, 801, 803, 805).

   No 801 or 803 `ERROR` frame has been seen on the websocket. They are added by analogy: an
   `ERROR` with either code would otherwise reconnect with the same dead token forever.
5. **Command replay stays safe.** 801 and 803 are token checks at the gateway, like 800 and 805,
   so a rejected command never reached the device. The single retry of `Set` after them is the
   same retry as after 805.
6. **`WatchUpdates` on a temporary renewal failure.**
   - It logs at `Warn` (`gobluetti: watch: token renewal failed`, with `err`; no token, since
     neither `*OAuthError` nor a transport error carries one).
   - It then falls through to the normal session-ended path: the session log line, the backoff
     wait, and the doubling delay.
   - The next session gets the same `ERROR` and tries the refresh again. During an SSO outage this
     means at most one refresh and one websocket dial per backoff step, at most every 30 s.

   Alternative: retry only the refresh, without reconnecting. Rejected: it needs a second loop,
   and a reconnect is cheap and also confirms that the server still rejects the token.
7. **Deviation from the pinned upstream.** `f2733a4` renews only on 800 and 805, and asks for a new
   sign-in on any refresh failure. We follow the community fork, because it observed 801 and 803
   on the production gateways and splits refused from temporary failures. Re-check when we re-pin
   upstream.

## Risks / Trade-offs

- [SSO answers a really dead refresh token with a 5xx] → The caller never gets `ErrLoginRequired`,
  and `WatchUpdates` keeps retrying every 30 s. REST calls still fail visibly, with the cause in
  the chain. No such answer has been reported: the fork and our tests see `invalid_grant` with
  HTTP 400.
- [A caller relied on `ErrLoginRequired` for every renewal failure] → The READMEs state the new
  rule. The rule is narrower, so prompting the user less often is the intended effect.
- [During an SSO outage every REST call that hits a rejection makes its own refresh attempt] →
  Calls are serialized under `mu`, and each caller already sees an error and backs off. A throttle
  stays out until it is needed.

## Migration Plan

No data or configuration changes. Release notes say when `ErrLoginRequired` is returned and that
801 and 803 now renew the token. Rollback is a revert of the commit.
