# Design

## Evidence

Read-only checks with the owner's go-ahead, with a raw STOMP client that sends the same
`CONNECT` as `watchSession`, on 2026-12-01 Kyiv time, with a token from a fresh login:

- 00:14: `CONNECTED` (`heart-beat:0,0`, `version:1.1`) after 157.9 s; no push in the next 22 s.
- 00:17: `CONNECTED` after 86.3 s; then no frame at all for 8.5 minutes (no push, no heartbeat).
- 00:27: `devices` in 249 ms, `deviceStates` in 76 ms: the AP300 `online`, `SOC` `100`,
  `DsgFullTime` `33066`, every power code `0` while the consumer measured 0.9–2.2 kW into the
  station. The cloud's realtime data for this station had stopped; the client cannot change that.

## Decision: 5 minutes

Twice the slowest measured answer (158 s), rounded up. Upstream waits without limit, but a
session that never answers must still end, or `Watch` hangs with it. It is `30 ×` the heartbeat
floor, as the other limits, so tests scale it. The dial limit (`connectTimeout`, 30 s) is a TCP and
TLS matter and stays.

Cost: when the gateway really never answers, a session ends every 5 minutes instead of every 30
seconds plus backoff: fewer dials, and the log still shows `no CONNECTED` for each.
