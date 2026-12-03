# Spec Delta

## ADDED Requirements

### Requirement: Rejected upgrade
When the gateway answers the websocket upgrade with an HTTP status other than `101`, the reason the
session ended SHALL name that status code and its reason phrase, as in
`websocket upgrade rejected: HTTP 429 Too Many Requests`. The reason SHALL carry nothing else from
the response, no headers and no body. `Watch` SHALL reconnect under the reconnect rules whatever the
code.

#### Scenario: Gateway refuses the upgrade
- **WHEN** the gateway answers the websocket upgrade with `HTTP/1.1 503 Service Unavailable`
- **THEN** the session line's reason contains `HTTP 503 Service Unavailable`, `connected` is false, and `Watch` connects again after the reconnect delay

#### Scenario: Response body is not logged
- **WHEN** the gateway answers the upgrade with `403 Forbidden` and a body
- **THEN** the session line's reason contains `HTTP 403 Forbidden` and none of the body

#### Scenario: Status line unreadable
- **WHEN** the gateway closes the connection before sending a complete status line
- **THEN** the session ends with the dial error as before, and `Watch` connects again
