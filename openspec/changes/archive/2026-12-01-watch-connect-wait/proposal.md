# Proposal

## Why

A check with a valid token on 2026-12-01 showed that the BLUETTI gateway answered STOMP `CONNECT`
with `CONNECTED` after 158 and 86 seconds. `Watch` gives up on a session 30 seconds after
`CONNECT` and dials again, so while the gateway is that slow `Watch` never connects at all, and it
cannot receive a push even when the cloud sends one. The watch-liveness change read the same
symptom as "no answer": its probes waited 40 seconds, or used a revoked token. Upstream
(`custom_components/bluetti/api/websocket.py` at `70b3065b18eafe5cc53c6e44f0045819954d1b65`)
sets no limit on the wait for `CONNECTED`.

## What Changes

- **Changed timing:** `Watch` waits up to 5 minutes for `CONNECTED` after sending `CONNECT`
  (was 30 seconds). The websocket dial keeps its 30-second limit.
- README (both languages): a slow `CONNECTED` and the `no CONNECTED` log line explained with the
  measured delays.

No **BREAKING** changes.

## Capabilities

### Modified Capabilities

- `cloud-watch`: the wait for `CONNECTED`.
