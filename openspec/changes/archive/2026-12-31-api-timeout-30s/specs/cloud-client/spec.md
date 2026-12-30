# Spec Delta

## MODIFIED Requirements

### Requirement: Default request timeout
Without a caller-supplied HTTP client, every gateway API request SHALL time out after 30 seconds.
A caller-supplied HTTP client SHALL be used as is. SSO requests made by `Auth` keep their own
default.

#### Scenario: Gateway never answers
- **WHEN** the gateway accepts a request and never responds, and the caller supplied no HTTP client
- **THEN** the call fails after about 30 seconds

#### Scenario: Slow answer
- **WHEN** the gateway answers a command after 20 seconds, and the caller supplied no HTTP client
- **THEN** the call returns the gateway's answer instead of a timeout
