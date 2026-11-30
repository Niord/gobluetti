# Design

## Evidence

- Consumer report (gobluetti v0.2.1, one AP300): last push 2026-11-30 14:52 Kyiv time, then
  nothing for more than 8 hours while the station was online. `WatchUpdates` never returned. In
  the same hours `deviceStates` answered `"0"` for `ACLoadAllTotalPower` (from about 16:05) and
  `GridAllTotalPower` (from 19:40) while the real load was 470–900 W, and real values for `SOC` and
  `DsgFullTime`. Single reads with `SOC` `"0"` came now and then all day.
- Read-only check against the real gateway, 2026-11-30 23:50 to 2026-12-01 00:04 Kyiv time, with
  a raw STOMP client that sends the same `CONNECT` as `watchSession`: the websocket upgrade
  succeeded each time, and no frame at all came back in 6 minutes, then 3 × 40 seconds. The local
  token turned out to be revoked (REST: msgCode 800/805, SSO refresh: `invalid_grant`). A made-up
  token got the same silence, not the `ERROR` frame with msgCode 805 that upstream handles. So
  silence after `CONNECT` is no evidence about the token, and the gateway's STOMP side was not
  answering at all at that time. A check with a valid token was not possible without a new login.
- Upstream (`custom_components/bluetti/api/websocket.py` at
  `70b3065b18eafe5cc53c6e44f0045819954d1b65`) has no data liveness check and no reconnect on
  missing `CONNECTED`; it relies on the socket closing.

## Decisions

### Logging through an optional `*slog.Logger`
The library dropped session errors with a `shortcut` note that a callback would come when
callers need it. A callback would have to define an event type; `log/slog` is the standard
library and is what consumers already use. One `Info` line per ended session, with the reason as
an error value, the `connected` flag, the push count, and the delay before the next attempt. One
`Warn` line when an authentication `ERROR` makes the client renew the token. `Info`, not `Warn`,
for ended sessions: the gateway itself closes healthy sessions every 1 to 3 minutes.
Nil means no logging, so existing consumers see no change. Nothing logged carries the token or
the STOMP `user-name`; the `ERROR` frame's `message` header is logged, as it holds only msgCode
and text.

### 10 minutes without a push
Pushes came about every minute in October captures, about every 2 minutes in the push-state
check, and "every few minutes, irregularly" for the consumer. 10 minutes is about five times the
slowest observed cadence. A wrong guess costs one websocket dial and `SUBSCRIBE` per 10 minutes
for a quiet account, which is less than the existing 3-minute silence rule already costs. Any
`MESSAGE` frame counts, parseable or not: the rule checks the subscription, not the body. The
timer starts at `CONNECTED`. It is `60 ×` the heartbeat floor (10 s), so tests can scale it.

### No token renewal on an unanswered CONNECT
Considered and rejected: a made-up token gets the same silence as a revoked one, so a renewal
would only add SSO traffic during a gateway outage, and a failed SSO call would end `Watch` with
`ErrLoginRequired` for a cloud outage. A revoked token still surfaces through REST calls, which
renew on 800/805 and report `ErrLoginRequired`.

## deviceStates zeros

Not changed in the library. `flexString` keeps a JSON `null` as `""`, so a `"0"` was sent as
`"0"` (or `0`) by the cloud. Upstream has no cloud request that makes the station resume realtime
reporting, and the `/api/bluiotcodec` endpoints are out of scope. The power codes going to `"0"`
while pushes were absent fits the cloud filling them from the same realtime stream that stopped;
this could not be confirmed without a valid token.

## Risks

- A station that legitimately sends nothing for more than 10 minutes causes one reconnect per
  10 minutes. Acceptable load; visible in the log.
- During a gateway outage a consumer with a logger gets one `Info` line about every minute
  (30 s wait for `CONNECTED` plus up to 30 s backoff).
