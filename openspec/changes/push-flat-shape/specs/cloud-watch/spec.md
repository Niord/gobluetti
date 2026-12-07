# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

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
