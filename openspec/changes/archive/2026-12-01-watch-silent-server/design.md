# Design

## Context

See proposal.md - Why. In `watchSession` the read deadline is the smaller of two bounds once the
session is connected: a silence bound returned by `subscribe` from the server's `heart-beat`
header, and the push-liveness bound (`noPushSteps` × heartbeat floor after `CONNECTED` or the last
`MESSAGE`). For a server send interval of `0` the silence bound is `silentSteps` × floor
(3 minutes), which is always the smaller one. The 3-minute value was chosen in `push-state`
(2026-10-24) when a live session carried a push about every minute; on a quiet station that
cadence does not hold.

## Goals / Non-Goals

**Goals:** a quiet session after `heart-beat:0,0` lives until the push-liveness bound; the log
names that bound as the reason.

**Non-Goals:** detecting a half-open TCP connection faster than 10 minutes; changing the bound
for servers that announce heartbeats.

## Decisions

### The silence bound for a non-heartbeating server equals the push-liveness bound
`subscribe` returns `noPushSteps` × floor when the server send interval is `0`. The loop already
takes the earlier of the read bound and the push-liveness bound, and when the deadline expires
past `lastPush + noPush` it reports `no push for 10m0s`. Since `lastPush` is set at `CONNECTED`, the
two bounds coincide for the first wait and the push-liveness bound is the earlier one after a
`MESSAGE`. No new branch in the read loop; `silentSteps` is removed.

Alternatives:
- *No read deadline at all, as upstream.* The push-liveness bound already sets a deadline, so
  "none" would still be 10 minutes; returning a sentinel to mean "none" adds a special case for
  the same result.
- *A longer silence bound, e.g. 5 minutes.* Still the client cutting sessions the protocol
  declares healthy, with a number not backed by data.
- *Wait for a day of logs first.* The log line already shows the mechanism: every quiet session
  hits the client's own 3-minute deadline. More logs of the same deadline cannot show what
  happens after it.

### Test
`TestWatchSilentSession` keeps its fake gateway (`heart-beat:0,0`, then nothing) and now expects
the reconnect after about `noPushSteps` × floor and the `no push for` reason in the session log.
The case "silent server" in `TestWatchReconnects` (`heart-beat:20,0`, then nothing) stays and
guards the unchanged rule for servers that announce heartbeats.

## Risks / Trade-offs

- **[A dead connection to a non-heartbeating gateway is noticed after up to 10 minutes, not 3]** →
  The client sends a newline every 10 seconds; on a broken TCP path those writes eventually fail
  and the read returns an error earlier. Otherwise 10 minutes is the same bound already accepted
  for a session that has heartbeats but no pushes.
- **[If pushes never arrive in sessions older than 3 minutes, sessions now end every ~10 minutes
  instead of ~3]** → That is fewer reconnects, not more, and the log will show it.
- **[A callback blocked for more than 3 minutes no longer drops a non-heartbeating session]** →
  It now drops it at 10 minutes; the documented contract (return quickly) is unchanged.

## Migration Plan

Patch release after the change (v0.2.6). Rollback: restore the 3-minute bound.
