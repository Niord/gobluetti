# Design

## Context

See proposal.md - Why. `dialWatch` calls `websocket.Config.DialContext` from
`golang.org/x/net/websocket` (v0.61.0). That function dials TCP (TLS for `wss`), then runs the
client handshake, which reads the response with `http.ReadResponse` and, for any status other than
`101`, returns the bare `ErrBadStatus` and discards the response (`hybi.go`, `hybiClientHandshake`).
No hook in `Config` exposes the response: `Config.Dialer` is a `*net.Dialer`, so the connection
cannot be wrapped through it.

## Goals / Non-Goals

**Goals:** the status code and reason phrase of a refused upgrade reach the session end reason;
no new dependency; dial timeout, cancellation and TLS behave as before.

**Non-Goals:** reacting to particular codes; reading response headers such as `Retry-After`;
replacing `x/net/websocket`.

## Decisions

### Dial the connection ourselves and watch the status line pass
`dialWatch` opens the connection itself (`net.Dialer`, or `tls.Dialer` with the default config for
`wss`, the same as `x/net/websocket`'s `dialWithDialer`) and hands it to `websocket.NewClient`
wrapped in a small `net.Conn` whose `Read` copies bytes into a capped buffer until the first
`\n`. When `NewClient` fails with `ErrBadStatus`, the captured line `HTTP/1.1 503 Service
Unavailable` is parsed into code and phrase, and the error becomes
`websocket upgrade rejected: HTTP 503 Service Unavailable` wrapping `ErrBadStatus`. Any other
failure, or a line that does not parse, keeps the library's error.

The 30-second dial timeout is kept by setting the connection deadline for the handshake from the
dial context and clearing it afterwards; `context.AfterFunc` sets the deadline to now when the
context is cancelled, which is what `DialContext` does with its goroutine.

Alternatives:
- *Do the handshake with `net/http`* (a `GET` with `Upgrade` headers, then take the connection via
  the response body as `io.ReadWriteCloser`). Gives the full `*http.Response`, but re-implements the
  handshake `x/net/websocket` already does, nonce and accept check included.
- *Switch to a websocket module that returns the response* (for example `coder/websocket`). A new
  third-party dependency every consumer inherits, for one log field.
- *Log the code only when the library exposes it.* It does not, so this is "do nothing".

### Keep `ErrBadStatus` in the chain
The new error wraps `websocket.ErrBadStatus`, so `errors.Is` still identifies a refused upgrade
and the reconnect path, which does not look at the error, is untouched.

### Only the status line
Only the first line is captured, and at most 128 bytes of it. Headers and body are never kept, so
nothing the gateway echoes back (cookies, request details) can reach the log.

## Risks / Trade-offs

- [The handshake code path now differs from `DialContext`] → the dial is the same three calls the
  library makes; the existing watch tests run through it, and new tests cover a refused upgrade
  and cancellation during the handshake.
- [The first `Read` might not hold the whole status line] → the wrapper accumulates across reads
  until `\n` or the cap; a missing or truncated line falls back to the plain error.
- [A gateway that answers with a non-HTTP line] → parsing fails and the old error is kept.
