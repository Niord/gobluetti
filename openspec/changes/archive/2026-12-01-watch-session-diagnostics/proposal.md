# Proposal

## Why

The session log cannot tell a broken watch session from a healthy one that has nothing to report.
Sessions have been seen to reach `CONNECTED` and then end with the client's own read timeout 3 to
5.5 minutes later, with no push. That fits the 3-minute silence rule, which applies when the
server announces no heartbeats. Whether the server announced any, whether it sent any, and how
long the client waited for `CONNECTED` are not in the log line today. Without those facts the
silence thresholds cannot be judged, so they stay as they are until the log can answer.

## What Changes

- The `Info` line logged when a watch session ends (`gobluetti: watch session ended`) gains these
  fields:
  - `connect_wait`: time from the start of the websocket dial to `CONNECTED`, or to the end of
    the session when `CONNECTED` never came;
  - `heart_beat`: the `heart-beat` header of `CONNECTED` as received, empty when there was no
    `CONNECTED` or no header;
  - `last_frame`: what the last thing received was: a STOMP command (`CONNECTED`, `MESSAGE`,
    `ERROR`, `RECEIPT`, ...) or `heartbeat`, empty when nothing was received;
  - `since_last_frame`: time from the last thing received to the end of the session, or from the
    start of the dial when nothing was received;
  - `frames`: how many frames were received, server heartbeats included;
  - `heartbeats`: how many of those were server heartbeats.
- The existing fields (`err`, `connected`, `pushes`, `retry_in`) stay unchanged.
- No new field carries the token, the STOMP `user-name`, or the `destination` header.

No **BREAKING** changes: the exported API is unchanged, one log line gets more attributes.

Out of scope:
- changing any timeout or threshold (`silentSteps`, `noPushSteps`, `connectedSteps`): only once
  the new fields have shown what the server does;
- a per-push log line or a debug level;
- exposing session state to `onUpdate` callers.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `cloud-watch`: the "Session log" requirement lists the new attributes of the session-end line.

## Impact

- `watch.go`: `watchSession` reports the extra facts; `WatchUpdates` logs them.
- `watch_test.go`: the session-log test checks the new attributes.
- `client.go`: the `Client.Logger` doc comment mentions the timing and frame facts.
- README (both languages): one sentence on what the session line now carries.
- No dependency change. Consumers on v0.2.4 see the same line with more attributes.
