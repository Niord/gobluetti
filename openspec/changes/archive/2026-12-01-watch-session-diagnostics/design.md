# Design

## Context

See proposal.md (Why). Today `watchSession` returns `(connected, pushes, err)` and `WatchUpdates`
logs those with the backoff delay. A websocket message from the gateway holds one or more STOMP
frames, or only newlines (a server heartbeat); `parseFrames` drops the newlines, so heartbeats are
invisible after parsing. After `CONNECTED`, the read deadline is twice the server's announced send
interval, or `silentSteps × heartbeat` (3 minutes) when the server announces `0` or nothing.
Sessions have been seen to reach `CONNECTED` and then end with the client's own read timeout 3 to
5.5 minutes after the dial, with no push, which fits the second case; the log cannot confirm it.

## Goals / Non-Goals

**Goals:** the session line alone answers: how long `CONNECTED` took, what heartbeat the server
promised, whether it kept the promise, and what the client saw last before the session ended.

**Non-Goals:** changing any deadline; logging per frame; logging any header value besides
`heart-beat`.

## Decisions

### `watchSession` returns a small unexported struct
Six more facts do not fit a tuple. `watchSession` returns an unexported `watchStats` value (with
`connected` and `pushes` moved into it) and the error. `WatchUpdates` reads `connected` from it
for the backoff reset as now and logs the rest. Alternative: log inside `watchSession`. Rejected:
the line also needs `retry_in`, which only `WatchUpdates` knows, and one line per session is the
contract.

### A websocket message without frames counts as one heartbeat
The client already sends heartbeats as a lone `"\n"` message, and STOMP servers over websocket do
the same. A message that yields no frame after parsing is counted as one heartbeat, with
`last_frame=heartbeat`. A message with frames counts each frame and sets `last_frame` to the last
one's command; leading newlines before a frame are not counted separately. Counting each newline
was rejected: it would turn one `"\r\n"` into two heartbeats and say nothing more.

### `last_frame` logs the STOMP command as received
The command is the first line of a frame from the gateway: a short word with no account data.
Mapping it to a fixed set (MESSAGE, ERROR, ..., "other") would hide exactly the unexpected frame
the log is meant to find. `slog` quotes the value, so an odd command cannot break the line.

### `heart_beat` logs the header verbatim
The value is two numbers set by the server. Logging it raw (not the parsed durations) shows a
malformed or missing header for what it is; an empty value means no `CONNECTED` or no header.

### Times are measured from the start of the dial
`connect_wait` includes the dial (normally well under a second, at most `connectTimeout`), so one
clock covers dial failures, an unanswered `CONNECT`, and a slow `CONNECTED` alike. Durations are
logged as `time.Duration`, which `slog` text prints as `1m23.4s`.

### What is never logged
The `CONNECTED` frame also carries `user-name`, and `MESSAGE` frames carry `destination` with the
user id. Only the command and the `heart-beat` header leave the frame. The session-log test checks
that the user id from the fake gateway's `CONNECTED` and `MESSAGE` frames is absent from the log.

## Risks / Trade-offs

- [A consumer parses the line by position] → `slog` attributes are key/value; adding keys keeps
  the existing ones and their values.
- [The fields do not explain a quiet station either] → with `heartbeats` and `heart_beat` we can
  tell "server promised none and sent none" from "server sent heartbeats but no push"; a station
  with no change is still indistinguishable from a broken subscription, which is the 10-minute
  push rule's job and stays as it is.

## Migration Plan

Released as a patch tag (v0.2.5). Consumers update the dependency; nothing to configure.
