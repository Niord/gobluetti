# Spec Delta

## MODIFIED Requirements

### Requirement: Heartbeat
`Watch` SHALL send STOMP heartbeats (a newline) every 10 seconds, from the moment it sends
`CONNECT` until the session ends, whatever the server announces: the BLUETTI gateway closes a
websocket on which the client sent nothing for 60 seconds, and announces `heart-beat:0,0`. It
SHALL treat the connection as lost when nothing, heartbeats included, arrives within twice the
server's announced send interval, or within 3 minutes if the server announces none.

#### Scenario: Silent server
- **WHEN** the server announced heartbeats and then sends nothing for longer than twice that interval
- **THEN** `Watch` drops the connection and reconnects

#### Scenario: Gateway without heartbeats
- **WHEN** the server answers `CONNECTED` with `heart-beat:0,0`
- **THEN** `Watch` sends a newline every 10 seconds and waits up to 3 minutes for traffic before reconnecting

#### Scenario: Slow CONNECTED
- **WHEN** the server has not answered `CONNECT` yet
- **THEN** `Watch` already sends a newline every 10 seconds
