# Design

## Context

- `call` sends a request; `send`/`decodeEnvelope` report a rejected token as `expired` and drop its
  `msgCode`. `call` then runs `renew` and retries once. A second rejection becomes
  `ErrLoginRequired`.
- `renew` refreshes whenever the rejected token is still the current one. `lastRefresh` only limits
  the proactive refresh in `freshToken`.
- `WatchUpdates` reconnects without a delay after a successful `renew`. For any renewal error other
  than `ErrLoginRequired` it already falls through to the backoff.

Source for the behavior: bluetti-community/bluetti-home-assistant `1fd7aa7` (2.3.0), `oauth.py`
`async_force_refresh`: at most one forced refresh per `FORCE_REFRESH_FLOOR` (300 s), and a
rejection within it is an outage, not a sign-in problem.

## Goals / Non-Goals

**Goals:**
- `ErrLoginRequired` is returned only when a new login is the way out.
- A cloud that rejects every token costs at most one refresh per 5 minutes per client.

**Non-Goals:**
- Finding the data center. The fork probes `gwde` after a fresh token is rejected; we leave the
  choice to `GatewayURL`, which the READMEs describe.
- Retrying REST calls after a delay. The caller decides, as for a 502.
- Remembering the last renewal across processes. A new `Client` may always renew once.

## Decisions

1. **A second rejection is not `ErrLoginRequired`.** The sign-in server accepted the refresh token
   a moment before, so the login is alive. The two known causes are an outage, which passes, and an
   account held by another data center, where a new login gets the same 805. A login helps in
   neither. Alternative: keep `ErrLoginRequired` for 805 only. Rejected: the reports do not say
   which code the outage gave, and for a wrong data center it is still the wrong advice.
2. **Return the existing `*APIError`.** `decodeEnvelope` returns the rejection as an `*APIError`,
   and `call` recognizes the four codes, which replaces the `expired` result. The final error wraps
   it: `gobluetti: the renewed token was rejected: ...`. A new sentinel would add API; callers can
   match `*APIError` and its `MsgCode`.
3. **The 5-minute limit lives in `renew`,** the one place both REST and the websocket go through.
   `setToken` records when the token was issued. A separate field from `lastRefresh` is needed,
   because that one also counts failed refreshes, and after a failed one the next rejected call
   must try again ("Renewal failure"). A proactive refresh also issues a fresh token, so it counts.
4. **5 minutes, as in the fork.** The outage above lasted under a minute. The fork had an hour
   before and shortened it, because some accounts have tokens dropped within the hour (#65 there).
5. **`WatchUpdates` keeps its loop.** `renew` returns a non-login error for a fresh token, and the
   existing path backs off and reconnects. Only the "token rejected, renewing" log line would then
   be wrong, so its wording changes to "token rejected".
6. **Time in tests.** The limit is checked with `time.Since`. The internal tests move the recorded
   issue time back instead of waiting.

## Risks / Trade-offs

- [A renewed token is really revoked within 5 minutes] → Calls fail for up to 5 minutes, then the
  client renews. The fork accepts the same.
- [A caller relied on `ErrLoginRequired` to notice a wrong data center] → The READMEs describe the
  new error (`msgCode` 805, "the renewed token was rejected") and point to `GatewayURL`.
- [A login that SSO still renews but the gateway will never accept] → The caller sees a lasting
  `*APIError` instead of a login prompt. No such case is known apart from the wrong data center.
- [msgCode 400, 403 and 600 on the websocket also go through `renew`] → They no longer loop
  without a delay either.

## Migration Plan

Release notes state the narrower `ErrLoginRequired`. Rollback is a revert of the commit.
