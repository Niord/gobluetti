# Design

## Evidence

Read-only probes with the owner's go-ahead, 2026-12-01 Kyiv time, a raw STOMP client sending the
same `CONNECT` as `watchSession`, with a valid token:

| probe | client keep-alive | `CONNECTED` after | end |
|---|---|---|---|
| (a) 00:55 | none | 46.5 s (SUBSCRIBE sent then) | EOF at 106.5 s, 60.0 s after the client's last frame |
| (b) 00:57 | `\n` every 10 s | 114.5 s | alive at the 300 s limit |
| (c) 01:02, session 1 | every 10 s | 107.8 s | alive at the 270 s limit |
| (c) 01:02, session 2, 30 s later | every 10 s | 113.2 s | alive at the 240 s limit |

Earlier the same day: 86.3 s and 157.9 s to `CONNECTED` with a 10 s keep-alive, no EOF.
The consumer's v0.2.3 log: `no CONNECTED: EOF` about 60 s after each dial, and one connected
session closed about 90 s after the dial. In October captures the gateway "closed sessions by
itself 1 to 3 minutes after" the dial: the same idle cut.

Conclusions: an idle cut of 60 s on the client's side of the connection; not a token issue (fresh
tokens in both); two concurrent sessions on one account do not drop each other. No push came in
any probe: the cloud's realtime data for the station was down at the same time.

## Decision: 10 seconds from CONNECT on

- Before `CONNECTED`, STOMP allows end-of-line bytes between frames, and the gateway accepted
  them (probes b, c).
- 10 seconds is the heartbeat floor and what `CONNECT` offers as the client's send interval, so it
  never violates a negotiated interval, which is at least that. One newline every 10 seconds is
  negligible load.
- Deviation from upstream, which sends every 55 seconds after `CONNECTED`: 55 s leaves 5 s of
  margin against a 60 s cut and does nothing during a slow `CONNECT`.
- `keepAliveSteps` goes away; the read timeouts stay as they are.

## Not answered

- What the BLUETTI app sends: comparing the handshake with the app needs a capture of the app's
  TLS traffic, which this environment cannot make. The app shows the station normally; whether it
  gets live power over the cloud websocket, another cloud channel, or local Bluetooth is unknown.
