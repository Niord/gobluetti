# Spec Delta

## MODIFIED Requirements

### Requirement: Watch lifecycle
`Watch` SHALL block. For every change notification it calls the caller's function with the
device serial number. It returns only when the context is done (an error matching the context's
error) or when the token cannot be renewed (an error matching `ErrLoginRequired`). A temporary
renewal failure SHALL NOT end it. The callback SHALL run on a single goroutine, one call at a time.

#### Scenario: Context cancelled
- **WHEN** the caller cancels the context while `Watch` is connected
- **THEN** `Watch` closes the connection and returns an error matching `context.Canceled`

### Requirement: Authentication errors
When the server sends a STOMP `ERROR` whose `message` header holds JSON with `msgCode` 400, 403,
600, 800, 801, 803, or 805, `Watch` SHALL refresh the token, notify the token callback, and
reconnect at once. If the refresh is refused (see "Renewal failure" in `cloud-client`), `Watch`
SHALL return an error matching `ErrLoginRequired`. After any other refresh failure `Watch` SHALL
log it at `Warn` level and reconnect under the reconnect rules.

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
