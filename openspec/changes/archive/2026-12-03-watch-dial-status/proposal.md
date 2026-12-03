# Proposal

## Why

When the gateway refuses the websocket upgrade, `Watch` logs only
`dial: websocket.Dial wss://…: bad status`. `golang.org/x/net/websocket` drops the HTTP status, so
a token problem (401/403), rate limiting (429), and a gateway outage (5xx) all look the same. A
day-long log from a consumer showed 42 such failures in a row, and there was no way to tell which
of these it was. Knowing the code is the precondition for deciding whether `Watch` should react
differently to any of them.

## What Changes

- When the gateway answers the websocket upgrade with a status other than `101`, the error that
  ends the session carries that status code and reason phrase, for example
  `websocket upgrade rejected: HTTP 429 Too Many Requests`. It still matches
  `websocket.ErrBadStatus` with `errors.Is`.
- The reaction does not change: `Watch` reconnects under the existing reconnect rules for every
  status code. Reacting to specific codes (renewing the token on 401/403, longer backoff on 429)
  is left for a later change, once logs show which codes actually occur.
- Nothing else from the response (headers, body) goes into the error or the log.

## Capabilities

### New Capabilities

### Modified Capabilities
- `cloud-watch`: a failed websocket upgrade reports the HTTP status in the session's end reason.

## Impact

- `watch.go`: `dialWatch` opens the TCP/TLS connection itself and runs the handshake with
  `websocket.NewClient`, reading the status line as it passes. No new dependency.
- The text of the dial error changes. `Watch` does not return dial errors (it reconnects), so
  callers see the change only in the `Client.Logger` session line.
- No change to the exported API, requests sent, or reconnect timing.
