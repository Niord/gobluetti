# Proposal

## Why

The cloud sometimes rejects a token that the sign-in server issued seconds ago, and accepts the
same token again shortly after. On 2026-12-21 an account on the default gateway had its token and
the renewed one rejected, and the renewed one accepted about 40 seconds later
(bluetti-community/bluetti-home-assistant#131). We handle that badly in two ways:

- A REST call returns `ErrLoginRequired`, so the caller asks the user to log in, although the
  sign-in server has just accepted the login. A new login would get a token that is rejected too.
- `WatchUpdates` renews and reconnects at once after every authentication error. If the websocket
  keeps rejecting fresh tokens, it does so in a loop without any delay, hitting BLUETTI's sign-in
  server and gateway and rotating the refresh token each time. This follows from the code; it has
  not been observed.

## What Changes

- **BREAKING**: a call whose renewed token is rejected too returns an error that does not match
  `ErrLoginRequired`. It carries an `*APIError` with the gateway's `msgCode`. `ErrLoginRequired`
  now means only that the token cannot be renewed: there is no refresh token, or the sign-in
  server refused it.
- A token issued by a renewal less than 5 minutes ago is not renewed again when the cloud rejects
  it. A REST call then fails with that same kind of error, without a refresh and without a retry.
- `Watch`/`WatchUpdates` in that case keep the token and reconnect under the normal backoff
  (1 to 30 seconds) instead of at once.
- The READMEs explain the new error, also for European accounts on the default gateway. Those get
  `msgCode` 805 for every fresh token, and need `GatewayURL`, not a new login.

No new request, endpoint or exported identifier is added.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cloud-client`: "Expired token recovery" no longer covers a second rejection; new
  requirements define that error and limit renewals of a fresh token.
- `cloud-watch`: "Authentication errors" excludes fresh tokens; a new requirement reconnects with
  backoff when one is rejected.

## Impact

- Code: `client.go` (`call`, `send`, `decodeEnvelope`, `renew`, the `ErrLoginRequired` comment);
  `watch.go` needs at most a log wording change, since other renewal errors already back off.
- Tests: `client_test.go`, `watch_test.go`.
- Callers that match `ErrLoginRequired` stop prompting the user in these cases, and should treat
  the error as temporary.
- CLI: `gobluetti` no longer adds "run gobluetti-login" to this error.
- Upstream: deviates from `f2733a4`, follows the community fork (`oauth.py`, `FORCE_REFRESH_FLOOR`).
- Dependencies: none.
