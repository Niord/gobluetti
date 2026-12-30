# Design

## Context

`apiHTTPClient` (`client.go`) is `&http.Client{Timeout: 15 * time.Second}`, used for every
gateway request when `Client.HTTPClient` is nil. SSO uses its own `defaultHTTPClient` with 30 s
(`auth.go`). `TestDefaultAPITimeout` (`client_internal_test.go`) pins the value and checks that
the two defaults are separate clients.

The archived change `2026-10-24-push-state` lowered the timeout from 30 s to 15 s ("Default
timeout 15 seconds" in its `design.md`). This change reverses that decision; see proposal.md for
the new evidence.

## Goals / Non-Goals

**Goals:**
- Let slow but successful answers (observed: 8.5 s, 19 s, 20 s) reach the caller, commands above
  all.

**Non-Goals:**
- Retries. The reasons from `push-state` still hold: a retry adds load to a struggling gateway,
  and a retried command can switch a station twice.
- Separate timeouts per call (reads vs commands). One default is simpler, and a caller with other
  needs passes its own `HTTPClient`.

## Decisions

1. **30 seconds, not 20 or 60.** 30 s is above every slow answer reported so far (the largest
   that still arrived was 20 s, apart from one 43 s answer in our own October data), matches
   `pybluetti`, and matches our SSO default. A longer wait mostly holds callers during outages,
   when answers do not come at all.
2. **Keep two separate default clients.** The values are now equal, but sharing one client would
   tie SSO to gateway tuning. `TestDefaultAPITimeout` keeps checking that they are separate.
3. **The test pins the value.** A behavioral test would have to wait 30 s of real time: the
   in-memory `httptest.NewTestServer` that would let `synctest` fake the clock needs Go 1.27, and
   the module's `go` directive is 1.26. So the internal test checks the default client's
   `Timeout`, as it does today.

## Risks / Trade-offs

- [During an outage each hanging call holds its caller for 30 s instead of 15] → Callers that poll
  on a timer should not start a new call while one is pending. Callers that need 15 s pass an
  `HTTPClient`. `WatchUpdates` makes no REST call and is unaffected.
- [A command can still be answered after 30 s, so the "unknown outcome" case does not go away] →
  It becomes rarer. The README already warns that commands switch real power. Callers should read
  the state before retrying a command that timed out.
