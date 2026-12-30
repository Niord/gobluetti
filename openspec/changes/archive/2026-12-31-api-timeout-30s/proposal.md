# Proposal

## Why

Gateway API calls time out after 15 seconds by default. The `push-state` change chose 15 s
because healthy answers took about 0.3 s, and slow ones took 19 s, 43 s or never. Newer reports
show that slow answers that still arrive are common enough to matter:

- `pybluetti` 0.2.10 raised its request timeout from 10 s to 30 s. One account's command was
  answered in 8.5 s, and another account's setup kept timing out at 10 s
  (bluetti-community/pybluetti `81dc524`, bluetti-community/bluetti-home-assistant#81).
- The community fork saw a `deviceStates` answer arrive after 20 s on a Balco 500
  (bluetti-community/bluetti-home-assistant, CHANGELOG 2.2.0).

With 15 s the client gives up on such answers. For a read this costs one failed call. For a
command (`Set`) it is worse: the call returns an error, while the gateway may still deliver the
command and switch the station. The caller cannot tell whether it did, and a retry may send it
twice.

## What Changes

- Without a caller-supplied HTTP client, every gateway API request times out after 30 seconds
  instead of 15.
- A caller-supplied `HTTPClient` is used as is, and SSO keeps its own 30-second default, as now.
- The `HTTPClient` field comment and both READMEs say 30 seconds.
- Nothing else changes: no retry is added, and no request or exported identifier changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cloud-client`: "Default request timeout" changes from 15 to 30 seconds.

## Impact

- Code: `apiHTTPClient` and the `HTTPClient` field comment in `client.go`;
  `TestDefaultAPITimeout` in `client_internal_test.go`.
- Docs: the "API calls time out" line in `README.md` and `README_uk.md`.
- Callers: during an outage a hanging call holds its caller for up to 30 s instead of 15.
  `WatchUpdates` is not affected, since it makes no REST call. Callers that want the old limit can
  pass an `HTTPClient` with a 15-second timeout.
- Upstream: `f2733a4` sets no timeout on its API requests (`api/bluetti.py`, so aiohttp's
  five-minute default applies). Its one explicit timeout, a download in `api/product_client.py`,
  is 30 s. 30 s also matches `pybluetti` and our SSO default.
- Dependencies: none.
