# Proposal

## Why

The BLUETTI gateway answers `CONNECT` with `heart-beat:0,0` and, on a quiet station, sends nothing
at all after `CONNECTED`. For a server that announces no heartbeats, `Watch` treats 3 minutes
without traffic as a dead connection. The session log added in `watch-session-diagnostics` shows
connected sessions ending exactly 3 minutes after `CONNECTED`, with one frame received
(`CONNECTED`) and no heartbeat. So the client, not the server, ends every quiet session, about every
3.5 to 5.5 minutes including the `CONNECTED` wait. The 10-minute push-liveness rule never gets a
chance to apply, and it is still unknown whether a push would arrive in a session older than
3 minutes.

Under STOMP, `heart-beat:0,0` means the server will not send heartbeats, so silence after it is
expected, not a fault. Upstream sets no read deadline on its websocket at all.

## What Changes

- When `CONNECTED` announces that the server sends no heartbeats (send interval `0`, or no
  `heart-beat` header), a connected session SHALL no longer end after 3 minutes of silence. It is
  bounded only by the existing push-liveness rule: 10 minutes without a `MESSAGE`, counted from
  `CONNECTED` or the last `MESSAGE`. The session-log `err` for such an end is the existing
  `no push for 10m0s`.
- Unchanged: a server that announces a send interval keeps the deadline of twice that interval;
  `Watch` still sends a newline every 10 seconds from `CONNECT` on; the 5-minute wait for
  `CONNECTED`, the 30-second dial timeout, and the reconnect delays stay as they are.

No **BREAKING** changes: the exported API is unchanged. Consumers see fewer reconnects on a quiet
gateway, and a dead connection to a gateway that announces no heartbeats is noticed after up to
10 minutes instead of 3.

Out of scope:
- dropping a session when the client's own heartbeat write fails;
- any change for servers that announce heartbeats;
- the push-liveness interval itself.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `cloud-watch`: the "Heartbeat" requirement drops the 3-minute silence rule for servers that
  announce no heartbeats; such sessions fall under "Push liveness".

## Impact

- `watch.go`: the read deadline after `CONNECTED` without announced heartbeats; the `silentSteps`
  constant goes away.
- `watch_test.go`: `TestWatchSilentSession` expects the reconnect after the push-liveness interval
  and the `no push for` reason.
- README (both languages): no threshold there changes; the existing 10-minute sentence becomes
  accurate for this gateway. Checked, edited only if wording needs it.
- No dependency change.
