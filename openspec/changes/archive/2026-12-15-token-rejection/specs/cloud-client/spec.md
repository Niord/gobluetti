# Spec Delta

## MODIFIED Requirements

### Requirement: Expired token recovery
When the gateway answers with `msgCode` 800, 801, 803 or 805, the client SHALL refresh the token
and retry the call once, whatever the token's stored expiry. When the refresh is refused (see
"Renewal failure"), or the retry again gets one of those four codes, the call SHALL return an
error matching `ErrLoginRequired`. Any other non-zero `msgCode` SHALL be returned as `*APIError`
without a refresh.

#### Scenario: Expired token renewed
- **WHEN** a call gets msgCode 805 and the refresh succeeds
- **THEN** the call is retried once with the new token and returns its result

#### Scenario: Token revoked before its expiry
- **WHEN** a call with a token that expires in 30 days gets msgCode 800 and the refresh succeeds
- **THEN** the call is retried once with the new token, returns its result, and the token callback receives the new token

#### Scenario: Token missing or failing verification
- **WHEN** a call gets msgCode 801 or 803 and the refresh succeeds
- **THEN** the call is retried once with the new token and returns its result

#### Scenario: Revoked again after refresh
- **WHEN** a call gets msgCode 800, the refresh succeeds, and the retry gets msgCode 800 again
- **THEN** the call returns an error matching `ErrLoginRequired`

#### Scenario: Rejected with another code after refresh
- **WHEN** a call gets msgCode 805, the refresh succeeds, and the retry gets msgCode 803
- **THEN** the call returns an error matching `ErrLoginRequired`

#### Scenario: Other gateway error
- **WHEN** a call gets msgCode 1001
- **THEN** the call returns an `*APIError` with `MsgCode` 1001 and no refresh is made

#### Scenario: Refresh token rejected
- **WHEN** a call gets msgCode 805 and SSO rejects the refresh with `invalid_grant`
- **THEN** the call returns an error matching `ErrLoginRequired`, and the OAuth error is reachable through the error chain

### Requirement: Send a command
The client SHALL send a command with `POST /api/bluiotdata/ha/v1/fulfillment` and the JSON body
`{"sn": <sn>, "fnCode": <code>, "fnValue": <value>}`. It succeeds only when the gateway answers
`msgCode` 0. The client SHALL NOT validate the value itself, and SHALL NOT retry a command except
the single retry after 800, 801, 803 or 805.

#### Scenario: Turn AC output off
- **WHEN** the caller sends `SetCtrlAc` = `"0"` to `SN1`
- **THEN** the gateway receives `{"sn":"SN1","fnCode":"SetCtrlAc","fnValue":"0"}` exactly once

#### Scenario: Command retried after a rejected token
- **WHEN** the caller sends `SetCtrlAc` = `"0"` to `SN1`, the gateway answers msgCode 803, and the refresh succeeds
- **THEN** the gateway receives the command twice in total, the second time with the new token

## ADDED Requirements

### Requirement: Renewal failure
A refresh is refused when the token has no refresh token, or when SSO answers it with an HTTP 4xx
status other than 408 and 429. A refused refresh SHALL fail the call with an error matching
`ErrLoginRequired`. Any other refresh failure (a network error, a timeout, HTTP 408, 429 or 5xx,
or an unreadable answer) SHALL fail the call with an error that does not match `ErrLoginRequired`
and keeps the cause in its chain. A later rejected call SHALL try the refresh again.

#### Scenario: No refresh token
- **WHEN** a call gets msgCode 805 and the token has no refresh token
- **THEN** the call returns an error matching `ErrLoginRequired` and SSO receives no request

#### Scenario: Sign-in server unavailable
- **WHEN** a call gets msgCode 805 and SSO answers the refresh with HTTP 503, 429 or 408, or cannot be reached
- **THEN** the call returns an error that does not match `ErrLoginRequired`, and the cause (the `*OAuthError` with that status, or the network error) is reachable through the error chain

#### Scenario: Renewal after a temporary failure
- **WHEN** a call gets msgCode 805, SSO answers the refresh with HTTP 503, and a later call gets msgCode 805 while SSO is back
- **THEN** the later call refreshes the token, retries, and returns its result
