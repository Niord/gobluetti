# Spec Delta

## ADDED Requirements

### Requirement: Connect wait
After sending `CONNECT`, `Watch` SHALL wait up to 5 minutes for `CONNECTED`. A session without
`CONNECTED` within that time SHALL end and reconnect under the reconnect rules. The websocket dial
itself SHALL time out after 30 seconds.

#### Scenario: Slow gateway
- **WHEN** the gateway answers `CONNECT` with `CONNECTED` after 2.5 minutes
- **THEN** `Watch` keeps the session, subscribes, and reports its pushes without reconnecting

#### Scenario: No answer
- **WHEN** the gateway never answers `CONNECT`
- **THEN** `Watch` ends the session after 5 minutes and connects again
