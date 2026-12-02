## MODIFIED Requirements

### Requirement: Heartbeat
`Watch` SHALL send a newline heartbeat every 10 seconds from `CONNECT` until the session ends,
whatever the server announces (the gateway drops a websocket idle for 60 seconds). When
`CONNECTED` announces a server send interval, `Watch` SHALL treat the connection as lost when
nothing arrives within twice that interval. When it announces none (`0` or no `heart-beat`
header), `Watch` SHALL NOT end the session for silence alone; push liveness bounds it.

#### Scenario: Silent server
- **WHEN** the server announced heartbeats and then sends nothing for longer than twice that interval
- **THEN** `Watch` drops the connection and reconnects

#### Scenario: Gateway without heartbeats
- **WHEN** the server answers `CONNECTED` with `heart-beat:0,0`
- **THEN** `Watch` sends a newline every 10 seconds and keeps the session for as long as the push-liveness rule allows

#### Scenario: Quiet gateway without heartbeats
- **WHEN** the server answers `CONNECTED` with `heart-beat:0,0` and then sends nothing at all
- **THEN** `Watch` keeps the session for 10 minutes after `CONNECTED`, then ends it with a `no push for` reason and reconnects

#### Scenario: Slow CONNECTED
- **WHEN** the server has not answered `CONNECT` yet
- **THEN** `Watch` already sends a newline every 10 seconds
