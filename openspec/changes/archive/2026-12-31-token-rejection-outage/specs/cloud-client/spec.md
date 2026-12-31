# Spec Delta

## ADDED Requirements

### Requirement: Renewed token rejected
When the retry after a successful refresh again gets `msgCode` 800, 801, 803 or 805, the call SHALL
return an error that does not match `ErrLoginRequired` and has an `*APIError` with the retry's
`msgCode` in its chain. The error text SHALL carry no token.

#### Scenario: Account held by another data center
- **WHEN** the default gateway answers msgCode 805 to a call and again to its retry with the renewed token
- **THEN** the gateway receives the call twice, SSO receives one refresh, and the error carries an `*APIError` with `MsgCode` 805 and does not match `ErrLoginRequired`

### Requirement: Rejection of a fresh token
When the gateway rejects a token that a renewal by this client issued less than 5 minutes ago, the
client SHALL NOT refresh it again. The call SHALL fail without a retry, with an error that does not
match `ErrLoginRequired` and has an `*APIError` with the gateway's `msgCode` in its chain. Later
calls SHALL keep using that token. Failed refreshes SHALL NOT count as a renewal.

#### Scenario: Rejected again within 5 minutes
- **WHEN** a token was renewed 1 minute ago and a call with it gets msgCode 800
- **THEN** SSO receives no request, the gateway receives the call once, and the error carries an `*APIError` with `MsgCode` 800 and does not match `ErrLoginRequired`

#### Scenario: The cloud recovers
- **WHEN** a freshly renewed token was rejected, and a call 1 minute later is answered with msgCode 0
- **THEN** that call returns its result with the same token and no refresh is made

#### Scenario: Rejected after 5 minutes
- **WHEN** a token was renewed 6 minutes ago and a call with it gets msgCode 800
- **THEN** the client refreshes the token and retries the call once

#### Scenario: Token from the caller
- **WHEN** the first call of a new client gets msgCode 805
- **THEN** the client refreshes the token, however recently the caller obtained it

## MODIFIED Requirements

### Requirement: Expired token recovery
When the gateway answers with `msgCode` 800, 801, 803 or 805, the client SHALL refresh the token
and retry the call once, whatever the token's stored expiry, unless "Rejection of a fresh token"
applies. When the refresh is refused (see "Renewal failure"), the call SHALL return an error
matching `ErrLoginRequired`. Any other non-zero `msgCode` SHALL be returned as `*APIError` without
a refresh.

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
- **THEN** the call returns an error that does not match `ErrLoginRequired` and carries an `*APIError` with `MsgCode` 800

#### Scenario: Rejected with another code after refresh
- **WHEN** a call gets msgCode 805, the refresh succeeds, and the retry gets msgCode 803
- **THEN** the call returns an error that does not match `ErrLoginRequired` and carries an `*APIError` with `MsgCode` 803

#### Scenario: Other gateway error
- **WHEN** a call gets msgCode 1001
- **THEN** the call returns an `*APIError` with `MsgCode` 1001 and no refresh is made

#### Scenario: Refresh token rejected
- **WHEN** a call gets msgCode 805 and SSO rejects the refresh with `invalid_grant`
- **THEN** the call returns an error matching `ErrLoginRequired`, and the OAuth error is reachable through the error chain
