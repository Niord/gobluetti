# Proposal

## Why

A consumer saw `WatchUpdates` deliver nothing for more than 8 hours while the station was online.
`WatchUpdates` did not return and the consumer had nothing to log: the library drops every
session error, so a consumer cannot tell a healthy quiet session from a loop of failed ones.

A read-only check against the real gateway on 2026-11-30/12-01 showed one failure that the
library cannot report today: the gateway accepted the websocket upgrade and then answered STOMP
`CONNECT` with nothing, for a revoked token and for a made-up one alike, in five attempts over
about 10 minutes. `WatchUpdates` then waits 30 seconds for `CONNECTED`, reconnects, and repeats
for ever without a trace. An earlier capture (push-state change) also saw a connection that stayed
open but delivered no push for 24 minutes, while a new connection got pushes within 45 seconds.
Nothing in the session today guards against traffic that keeps the socket alive without data.

## What Changes

- New optional field `Client.Logger *slog.Logger`. When set, `Watch`/`WatchUpdates` log why each
  websocket session ended (dial failure, no `CONNECTED`, read error or silence, server `ERROR`,
  no push), whether it had been connected, how many pushes it delivered, and the reconnect
  delay; and they log a token renewal after an authentication error. Nil (the default) keeps the
  library silent. Tokens and the STOMP `user-name` are never logged.
- **Changed timing:** a connected session that receives no `MESSAGE` frame for 10 minutes is
  dropped and a new session subscribes again, even if heartbeats or other frames keep arriving.
- `gobluetti watch` logs these session events to stderr.
- README (both languages): the logger, the 10-minute rule, and how to read a long push gap.

No **BREAKING** changes: one field is added, every existing identifier and signature stays.

Out of scope:
- treating an unanswered `CONNECT` as an authentication error: a made-up token got the same
  silence, so silence says nothing about the token. REST calls still renew or report
  `ErrLoginRequired`;
- any request that asks the station or the cloud to resume realtime reporting: upstream has none
  on the cloud path;
- filtering `deviceStates` values: the zeros came in the cloud's answers (see design.md).

## Capabilities

### Modified Capabilities

- `cloud-watch`: session logging and the 10-minute push liveness rule.
