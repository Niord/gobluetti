# cloud-watch Specification

## Purpose

Lets Go programs learn within seconds that a BLUETTI device changed, through the cloud
gateway's websocket, instead of polling the device state on a timer.

## Requirements

### Requirement: Watch lifecycle
`Watch` SHALL block. For every change notification it calls the caller's function with the
device serial number. It returns only when the context is done (an error matching the context's
error) or when the token cannot be renewed (an error matching `ErrLoginRequired`). A temporary
renewal failure SHALL NOT end it. The callback SHALL run on a single goroutine, one call at a time.

#### Scenario: Context cancelled
- **WHEN** the caller cancels the context while `Watch` is connected
- **THEN** `Watch` closes the connection and returns an error matching `context.Canceled`

### Requirement: Websocket endpoint
`Watch` SHALL connect to `wss://<gateway host>/api/edgeiotgw/ws-coordination/websocket`. The
gateway host comes from the same rule as API requests: the token's `host`, or
`gw.bluettipower.com`. An `http://` gateway URL maps to `ws://`.

#### Scenario: Default gateway
- **WHEN** the token has no `host`
- **THEN** `Watch` connects to `wss://gw.bluettipower.com/api/edgeiotgw/ws-coordination/websocket`

### Requirement: STOMP session
After the websocket opens, `Watch` SHALL send a STOMP `CONNECT` frame. The frame carries
`accept-version:1.0,1.1,2.0`, a `heart-beat` header, `host`, and the same `Authorization`,
`x-os`, `x-app-key` and `x-app-ver` values as API requests. On `CONNECTED` it SHALL subscribe to
`/ws-subscribe/user/<user-name>/notify`, where `user-name` is that frame's header. A `CONNECTED`
frame without `user-name` is a connection failure.

#### Scenario: Subscribe after connect
- **WHEN** the server answers `CONNECTED` with `user-name:u42`
- **THEN** `Watch` sends `SUBSCRIBE` with `destination:/ws-subscribe/user/u42/notify` and `ack:auto`

### Requirement: Change notifications
For each `MESSAGE` frame whose JSON body has a device serial number, either at
`data.message.deviceSn` (nested shape) or at `data.deviceSn` (flat shape), `Watch` SHALL call the
callback with that serial number. When `data.message` is an object with a non-empty `deviceSn`,
that serial number SHALL be used. Messages without a serial number in either place, or with a
body that is not valid JSON, SHALL be ignored, and the session continues.

#### Scenario: Device changed
- **WHEN** a `MESSAGE` arrives with body `{"data":{"message":{"deviceSn":"SN1"}}}`
- **THEN** the callback is called once with `SN1`

#### Scenario: Device changed, flat shape
- **WHEN** a `MESSAGE` arrives with body `{"message":"OK","data":{"deviceSn":"SN1"}}`
- **THEN** the callback is called once with `SN1`

#### Scenario: Both shapes in one body
- **WHEN** a `MESSAGE` arrives with body `{"data":{"deviceSn":"SN2","message":{"deviceSn":"SN1"}}}`
- **THEN** the callback is called once with `SN1`

#### Scenario: Malformed message
- **WHEN** a `MESSAGE` arrives with body `not json`
- **THEN** the callback is not called and `Watch` keeps running

### Requirement: State updates
`WatchUpdates` SHALL run the same session as `Watch`, with the same lifecycle, reconnect, and
authentication rules. It SHALL call its callback once for every `MESSAGE` frame that `Watch`
would report, passing an update with the serial number. It SHALL NOT make any REST request.
`Watch` SHALL keep calling its callback with the serial number only.

#### Scenario: Same notifications as Watch
- **WHEN** a `MESSAGE` arrives with body `{"data":{"message":{"deviceSn":"SN1"}}}`
- **THEN** the `WatchUpdates` callback is called once with an update for `SN1` that has no values

#### Scenario: REST never answers
- **WHEN** the gateway's REST endpoints never respond and a `DEVICE_REALTIME_STATUS` push for `SN1` arrives
- **THEN** the callback receives the push's values for `SN1`, and the gateway receives no REST request

### Requirement: Push body
A device notification body SHALL be read from the shape chosen under "Notification shapes". The
update SHALL carry the message type as sent. It SHALL carry every `payload` field whose value is
a string, number, or boolean, as text under its push name, except `allFieldIsNull` and
`timestamp`. A `null` field means "not in this push" and SHALL be left out.

#### Scenario: Battery pack push
- **WHEN** a push has payload `{"allFieldIsNull":false,"batteryVoltage":"520.5","batterySoc":null}`
- **THEN** the update's fields are `batteryVoltage` = `"520.5"` only

#### Scenario: Numeric field
- **WHEN** a payload field is the JSON number `62`
- **THEN** the update carries it as `"62"`

### Requirement: Notification shapes
A device notification SHALL be read as `{"data":{"message":{"deviceSn","messageType","payload"}}}`
(nested shape) when `data.message` is an object with a non-empty `deviceSn`, and as
`{"data":{"deviceSn","messageType","payload"}}` (flat shape) otherwise. All three parts SHALL
come from the same shape.

#### Scenario: Flat realtime push
- **WHEN** a push body is `{"message":"OK","data":{"deviceSn":"SN1","messageType":"DEVICE_REALTIME_STATUS","payload":{"timestamp":"2026-01-15 20:00:00","batterySoc":"80"}}}`
- **THEN** the update for `SN1` has type `DEVICE_REALTIME_STATUS`, time `2026-01-15T12:00:00Z`, field `batterySoc` = `"80"`, and value `SOC` = `"80"`, the same as the nested push with that content

#### Scenario: Parts are not mixed across shapes
- **WHEN** a push body is `{"data":{"payload":{"batterySoc":"10"},"message":{"deviceSn":"SN1","messageType":"DEVICE_REALTIME_STATUS"}}}`
- **THEN** the update for `SN1` has no fields and no values

### Requirement: Values by function code
For a `DEVICE_REALTIME_STATUS` push, the update SHALL also carry values by function code, mapped
from push fields: `batterySoc`→`SOC`, `powerGridIn`→`GridAllTotalPower`,
`powerAcOut`→`ACLoadAllTotalPower`, `powerPvIn`→`PVAllTotalPower`,
`powerDcOut`→`DCLoadAllTotalPower`, `acSwitch`→`SetCtrlAc`, and `dsgEmptyTime`→`DsgFullTime`. A
code SHALL be present only when its push field is. Other message types SHALL carry no values.

#### Scenario: Realtime status
- **WHEN** a `DEVICE_REALTIME_STATUS` push has `batterySoc` `"80"`, `powerAcOut` `"480"`, and `chgFullTime` `"900"`
- **THEN** the values are `SOC` = `"80"` and `ACLoadAllTotalPower` = `"480"`, and `chgFullTime` appears only among the fields

#### Scenario: Unknown message type
- **WHEN** a push has `messageType` `"SOMETHING_ELSE"` and payload `{"batterySoc":"50"}`
- **THEN** the update has that type, field `batterySoc` = `"50"`, and no values

### Requirement: Device timestamp
The update SHALL carry the time from `payload.timestamp`. That field has the form
`2006-01-02 15:04:05` in China Standard Time (UTC+8), with no zone. When the field is absent or
does not parse, the time SHALL be zero.

#### Scenario: Timestamp in China time
- **WHEN** `payload.timestamp` is `"2026-01-15 20:00:00"`
- **THEN** the update time is `2026-01-15T12:00:00Z`

### Requirement: Malformed pushes
A push body SHALL NEVER end the session or panic. A body without a serial number SHALL produce no
update. A body with a serial number SHALL produce an update with whatever else could be read: a
missing, `null`, or non-object `payload` gives no fields or values. A field of another JSON type
SHALL be skipped.

#### Scenario: Payload is not an object
- **WHEN** a push for `SN1` has `"payload":"oops"`
- **THEN** the callback receives an update for `SN1` with no fields and no values, and the session continues

#### Scenario: Message is not an object
- **WHEN** a push body is `{"data":{"message":"a string"}}`
- **THEN** the callback is not called and the session continues

### Requirement: Heartbeat
`Watch` SHALL send a newline heartbeat every 10 seconds from `CONNECT` until the session ends,
whatever the server announces (the gateway drops a websocket idle for 60 seconds). When
`CONNECTED` announces a server send interval, `Watch` SHALL treat the connection as lost when
nothing arrives within twice that interval. When it announces none (`0` or no `heart-beat`
header), `Watch` SHALL NOT end the session for silence alone; push liveness bounds it.

#### Scenario: Silent server
- **WHEN** the server announced heartbeats and then sends nothing for longer than twice that interval
- **THEN** `Watch` drops the connection and reconnects

#### Scenario: Gateway without heartbeats
- **WHEN** the server answers `CONNECTED` with `heart-beat:0,0`
- **THEN** `Watch` sends a newline every 10 seconds and keeps the session for as long as the push-liveness rule allows

#### Scenario: Quiet gateway without heartbeats
- **WHEN** the server answers `CONNECTED` with `heart-beat:0,0` and then sends nothing at all
- **THEN** `Watch` keeps the session for 10 minutes after `CONNECTED`, then ends it with a `no push for` reason and reconnects

#### Scenario: Slow CONNECTED
- **WHEN** the server has not answered `CONNECT` yet
- **THEN** `Watch` already sends a newline every 10 seconds

### Requirement: Reconnect
After a lost connection, a failed dial, or a non-authentication STOMP `ERROR`, `Watch` SHALL
reconnect. Delays start at 1 second and double up to 30 seconds. The delay resets after a
successful `CONNECTED`.

#### Scenario: Gateway restarts
- **WHEN** the connection drops twice in a row before `CONNECTED`
- **THEN** `Watch` waits about 1 second, then about 2 seconds, before the next attempts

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

### Requirement: Push liveness
`Watch` SHALL drop a session that received `CONNECTED` and then no `MESSAGE` frame for 10
minutes, counted from `CONNECTED` or the last `MESSAGE`, whatever other frames or heartbeats
arrive, and reconnect under the reconnect rules. Any `MESSAGE` frame resets the time, including
one whose body yields no update.

#### Scenario: Heartbeats without pushes
- **WHEN** a session keeps sending heartbeats but no `MESSAGE` frame for 10 minutes
- **THEN** `Watch` closes it, connects again, subscribes again, and reports the new session's pushes

### Requirement: Session log
When `Client.Logger` is set, `Watch` SHALL log at `Info` level, for every session that ends while
the context is live, why it ended, whether it had reached `CONNECTED`, how many `MESSAGE` frames it
delivered, and the delay before the next attempt. The same line SHALL also carry:

- `connect_wait`: the time from the start of the websocket dial to `CONNECTED`, or to the end of
  the session when no `CONNECTED` came;
- `heart_beat`: the `heart-beat` header of `CONNECTED` exactly as received, or empty when there
  was no `CONNECTED` or it had no such header;
- `last_frame`: the command of the last frame received (for example `CONNECTED`, `MESSAGE`,
  `ERROR`), `heartbeat` when the last thing received was a server heartbeat, or empty when
  nothing was received;
- `since_last_frame`: the time from the last frame or heartbeat received to the end of the
  session, or from the start of the dial when nothing was received;
- `frames`: the number of frames received, server heartbeats included;
- `heartbeats`: how many of those frames were server heartbeats.

Before renewing the token after an authentication `ERROR` it SHALL log at `Warn` level. No log
line SHALL contain the access token, the refresh token, the STOMP `user-name`, or a
`destination` header. When `Logger` is nil, `Watch` SHALL log nothing.

#### Scenario: CONNECT unanswered
- **WHEN** the gateway accepts the websocket and never answers `CONNECT`
- **THEN** after the connect timeout `Watch` logs that no `CONNECTED` came, with `connected` false, empty `heart_beat` and `last_frame`, `frames` 0, and reconnects

#### Scenario: Connected session goes silent
- **WHEN** the gateway answers `CONNECT` with `CONNECTED` carrying `heart-beat:0,20`, sends two heartbeats and one `MESSAGE`, and then closes the websocket
- **THEN** the session line has `connected` true, `pushes` 1, `heart_beat` `0,20`, `frames` 4, `heartbeats` 2, `last_frame` `MESSAGE` or `heartbeat` (whichever came last), and a `connect_wait` and `since_last_frame`

#### Scenario: No logger
- **WHEN** `Client.Logger` is nil and a session ends
- **THEN** nothing is logged and `Watch` reconnects as before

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

### Requirement: Fresh token rejected on the websocket
When an authentication `ERROR` rejects a token that a renewal by this client issued less than 5
minutes ago, `Watch` SHALL NOT refresh it. It SHALL keep the token, log at `Warn` level, and
reconnect under the reconnect rules.

#### Scenario: Outage that passes
- **WHEN** the server answers every `CONNECT` with `ERROR` msgCode 805 for 1 minute, and then accepts the renewed token
- **THEN** SSO receives one refresh, `Watch` reconnects after growing delays with the renewed token, and reports pushes once it is accepted
