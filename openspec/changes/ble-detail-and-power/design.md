# Design

## Context

`ble/conn.go` reads registers 10–49 and 91 for `State`, and writes only 3006 (pack selector),
3007, and 3008 through named methods (archived change `2026-11-10-ble-legacy`, decision 4: no
generic `Set(register, value)`). Every request goes through `Conn.request`: one at a time, 5 s
timeout, no retry, echo check for writes.

Register map source: bluetti_mqtt `bluetti_mqtt/core/devices/ac200m.py` and `core/devices/struct.py`
(branch `main`, the file the existing code cites at `ffe9b96`). The register numbers, scales,
enums, and the version formula below match that file. Upstream names register 3061
`auto_sleep_mode` and exposes it in `mqtt_client.py` as "Screen Auto Sleep Mode".

Pull request #1 (author Eugene Shershen) implemented most of this. Its register work is reused;
what differs is listed under Decisions.

## Goals / Non-Goals

**Goals:**
- Decode the AC200M detail registers that upstream polls, with typed fields and units in names.
- Add the two remaining upstream controls, power off and screen sleep, as named methods.

**Non-Goals:**
- A generic register write, the device clock (3031–3033), the "power off" switch as a readable
  state (upstream reads 3060 as a bool; we only write it).
- Changing how existing fields are read or named.

## Decisions

### 1. Three reads: 10–49, 70–92, 3061

Upstream polls 10/40, 70/21, 3001/61 and reads packs at 91/37. We need 91–92 for slot count and
battery voltage, and only 3061 from the control block. Reading 70–92 as one block covers the
detail registers and both pack-header registers in one request; reading 3061 alone avoids a
127-byte response for one value.

Alternatives: the pull request's four reads (10–49, 70–90, 91–92, 3061), which is one round trip
more for no gain; upstream's 3001–3061 block, which carries 60 registers we discard. A separate
`Details()` method that leaves `State` at two reads was considered and declined by the owner: one
`State` is simpler for callers.

Whether the station serves 70–92 and the single register 3061 in one request each is not proven:
upstream never reads exactly these ranges. Task 6 checks it on a real AC200MAX before archive; if
it fails, the reads fall back to upstream's split and the spec is updated through this change.

### 2. `ScreenSleep`, not `AutoSleep`

The pull request called the type `AutoSleep` and documented it as the station's sleep. Upstream
labels it the screen's auto-sleep, and a caller reading "auto sleep never" would assume the station
stays awake. Names: type `ScreenSleep` with `ScreenSleep30s`, `ScreenSleep1m`, `ScreenSleep5m`,
`ScreenSleepNever`; field `State.ScreenSleep`; method `Conn.SetScreenSleep`; CLI
`set <name> screen …`. `String` returns `30s`, `1m`, `5m`, `never`, or the number.

### 3. Field names carry units

Existing `State` fields end in their unit (`DCInputW`). New fields follow: `BatteryVoltageV`,
`PowerGenerationKWh`, `ACVoltageV`, `ACCurrentA`, `ACInverterW`, `ACFrequencyHz`,
`DCInputVoltageV`, `DCInputMeasuredW`, `DCInputCurrentA`. Firmware is `ARMVersion` and
`DSPVersion`, as strings such as `4008.05`, because they are labels, not numbers to compute with.
`ACMode` is a `uint16` type with constants `ACStop`, `ACInverter`, `ACBypassC`, `ACBypassD`,
`ACLoadMatch` and a `String` method that falls back to the number.

### 4. `PowerOff` keeps the write rules

`PowerOff` writes `1` to 3060 through the same path as every write: echo required, 5 s timeout,
no retry. If the station shuts down before it answers, the caller gets a timeout error and cannot
tell whether the station is off. We do not treat a timeout as success: the library cannot know,
and a false "off" is worse than an honest "unknown". The real-station check (task 6) records
whether the echo arrives; the doc comment then states what callers see.

After a power off the BLE link drops; the caller still closes the `Conn`.

### 5. Attribution

The commit that implements this credits the pull-request author with a `Co-authored-by` trailer
taken from the pull request's commit, and the pull request is closed with a comment explaining
why it was not merged as is (it edited the archived change, misnamed 3061, and added an unverified
power-off).

## Risks / Trade-offs

- [The station rejects the 70–92 or the single-3061 read] → `State` fails for every caller.
  Mitigation: real-station read check before archive; fall back to upstream's read split.
- [`State` makes one more round trip] → about one BLE exchange slower per call. Accepted for the
  extra readings.
- [Power off cuts whatever is plugged in] → only the caller's explicit call or CLI command sends
  it; the real-station check runs only with the owner's confirmation for that command.
- [Generation register 41 reads 0 on some units] → reported as read; no claim in docs about which
  units do this until seen.

## Migration Plan

Additive API; release as the next minor `ble/v0.x` tag. Rollback: retag the previous version; the
root cloud module is not touched.
