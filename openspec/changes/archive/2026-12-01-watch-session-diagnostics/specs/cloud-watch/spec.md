# Spec Delta

## MODIFIED Requirements

### Requirement: Session log
When `Client.Logger` is set, `Watch` SHALL log at `Info` level, for every session that ends while
the context is live, why it ended, whether it had reached `CONNECTED`, how many `MESSAGE` frames it
delivered, and the delay before the next attempt. The same line SHALL also carry:

- `connect_wait`: the time from the start of the websocket dial to `CONNECTED`, or to the end of
  the session when no `CONNECTED` came;
- `heart_beat`: the `heart-beat` header of `CONNECTED` exactly as received, or empty when there
  was no `CONNECTED` or it had no such header;
- `last_frame`: the command of the last frame received (for example `CONNECTED`, `MESSAGE`,
  `ERROR`), `heartbeat` when the last thing received was a server heartbeat, or empty when
  nothing was received;
- `since_last_frame`: the time from the last frame or heartbeat received to the end of the
  session, or from the start of the dial when nothing was received;
- `frames`: the number of frames received, server heartbeats included;
- `heartbeats`: how many of those frames were server heartbeats.

Before renewing the token after an authentication `ERROR` it SHALL log at `Warn` level. No log
line SHALL contain the access token, the refresh token, the STOMP `user-name`, or a
`destination` header. When `Logger` is nil, `Watch` SHALL log nothing.

#### Scenario: CONNECT unanswered
- **WHEN** the gateway accepts the websocket and never answers `CONNECT`
- **THEN** after the connect timeout `Watch` logs that no `CONNECTED` came, with `connected` false, empty `heart_beat` and `last_frame`, `frames` 0, and reconnects

#### Scenario: Connected session goes silent
- **WHEN** the gateway answers `CONNECT` with `CONNECTED` carrying `heart-beat:0,20`, sends two heartbeats and one `MESSAGE`, and then closes the websocket
- **THEN** the session line has `connected` true, `pushes` 1, `heart_beat` `0,20`, `frames` 4, `heartbeats` 2, `last_frame` `MESSAGE` or `heartbeat` (whichever came last), and a `connect_wait` and `since_last_frame`

#### Scenario: No logger
- **WHEN** `Client.Logger` is nil and a session ends
- **THEN** nothing is logged and `Watch` reconnects as before
