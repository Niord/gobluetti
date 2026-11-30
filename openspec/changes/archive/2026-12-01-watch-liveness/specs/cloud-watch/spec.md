# Spec Delta

## ADDED Requirements

### Requirement: Push liveness
`Watch` SHALL drop a session that received `CONNECTED` and then no `MESSAGE` frame for 10
minutes, counted from `CONNECTED` or the last `MESSAGE`, whatever other frames or heartbeats
arrive, and reconnect under the reconnect rules. Any `MESSAGE` frame resets the time, including
one whose body yields no update.

#### Scenario: Heartbeats without pushes
- **WHEN** a session keeps sending heartbeats but no `MESSAGE` frame for 10 minutes
- **THEN** `Watch` closes it, connects again, subscribes again, and reports the new session's pushes

### Requirement: Session log
When `Client.Logger` is set, `Watch` SHALL log at `Info` level, for every session that ends while
the context is live, why it ended, whether it had reached `CONNECTED`, how many `MESSAGE` frames it
delivered, and the delay before the next attempt. Before renewing the token after an
authentication `ERROR` it SHALL log at `Warn` level. No log line SHALL contain the access token,
the refresh token, or the STOMP `user-name`. When `Logger` is nil, `Watch` SHALL log nothing.

#### Scenario: CONNECT unanswered
- **WHEN** the gateway accepts the websocket and never answers `CONNECT`
- **THEN** after the connect timeout `Watch` logs that no `CONNECTED` came, with `connected` false, and reconnects

#### Scenario: No logger
- **WHEN** `Client.Logger` is nil and a session ends
- **THEN** nothing is logged and `Watch` reconnects as before
