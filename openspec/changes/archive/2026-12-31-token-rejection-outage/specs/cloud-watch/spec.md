# Spec Delta

## ADDED Requirements

### Requirement: Fresh token rejected on the websocket
When an authentication `ERROR` rejects a token that a renewal by this client issued less than 5
minutes ago, `Watch` SHALL NOT refresh it. It SHALL keep the token, log at `Warn` level, and
reconnect under the reconnect rules.

#### Scenario: Outage that passes
- **WHEN** the server answers every `CONNECT` with `ERROR` msgCode 805 for 1 minute, and then accepts the renewed token
- **THEN** SSO receives one refresh, `Watch` reconnects after growing delays with the renewed token, and reports pushes once it is accepted

## MODIFIED Requirements

### Requirement: Authentication errors
When the server sends a STOMP `ERROR` whose `message` header holds JSON with `msgCode` 400, 403,
600, 800, 801, 803, or 805, `Watch` SHALL refresh the token, notify the token callback, and
reconnect at once, unless the token is fresh. If the refresh is refused (see "Renewal failure" in
`cloud-client`), `Watch` SHALL return an error matching `ErrLoginRequired`. After any other refresh
failure `Watch` SHALL log it at `Warn` level and reconnect under the reconnect rules.

#### Scenario: Token expired on the websocket
- **WHEN** the server sends `ERROR` with `message:{"msgCode"\c805,"message"\c"token expired"}`
- **THEN** `Watch` refreshes the token and reconnects with the new token

#### Scenario: Token failing verification on the websocket
- **WHEN** the server sends `ERROR` with `message:{"msgCode"\c803}`
- **THEN** `Watch` refreshes the token and reconnects with the new token

#### Scenario: Refresh rejected
- **WHEN** after that error SSO rejects the refresh
- **THEN** `Watch` returns an error matching `ErrLoginRequired`

#### Scenario: Sign-in server unavailable
- **WHEN** after that error SSO answers the refresh with HTTP 503, and answers the next refresh with a new token
- **THEN** `Watch` logs a `Warn` line without the token, waits the reconnect delay, connects again, gets the same `ERROR`, refreshes successfully, and reconnects with the new token without returning
