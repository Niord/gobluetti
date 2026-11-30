# Proposal

## Why

On gobluetti v0.2.3 every watch session of a consumer ended about 60 seconds after the dial with
`no CONNECTED: EOF`, and a session that did reach `CONNECTED` ended with `read: EOF` about 60
seconds later, with no push. Read-only probes on 2026-12-01 against the real gateway showed why:
the gateway closes a websocket on which the client has sent nothing for 60 seconds. `Watch` sends
nothing between `CONNECT` and `CONNECTED`, which currently takes 46 to 158 seconds, and after
`CONNECTED` it sends a newline only every 60 seconds, right at the limit.

## What Changes

- **Changed timing:** `Watch` sends a STOMP heartbeat (a newline) every 10 seconds from the moment
  `CONNECT` is sent until the session ends, whatever the server announces (was: every 60 seconds
  after `CONNECTED` when the server announces none, as upstream does with 55 s). 10 seconds is the
  client send interval that `CONNECT` already offers in `heart-beat:10000,10000`.
- README (both languages): the 60-second idle cut.

No **BREAKING** changes.

## Capabilities

### Modified Capabilities

- `cloud-watch`: heartbeat timing.
