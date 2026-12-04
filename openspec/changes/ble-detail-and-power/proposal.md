# Proposal

## Why

The `ble` module reads only the headline numbers of a legacy station and controls only its AC
and DC outputs, while the station also reports firmware versions, the AC inverter path, DC input
sensors, and battery voltage, and accepts a power-off and a screen auto-sleep command
(bluetti_mqtt `core/devices/ac200m.py`). Pull request #1 by an outside contributor proposed these
additions; this change takes its register work, corrects what the review found (register 3061 is
the screen's auto-sleep, not the station's; the read pattern; field names), and records it as a
new change instead of editing the archived `ble-legacy` change.

## What Changes

- `State` gains: ARM and DSP firmware versions, total generation (kWh), battery voltage, AC
  output mode, AC voltage, current, inverter power, and frequency, DC input voltage, current,
  and measured power, and the screen auto-sleep setting.
- Reading the state reads registers 10–49, 70–92, and 3061: three reads instead of two today.
- New `Conn.PowerOff`: writes `1` to register 3060 and shuts the station down.
- New `Conn.SetScreenSleep` with type `ScreenSleep` (30 s, 1 min, 5 min, never): writes register
  3061. Other values are rejected without a write.
- The set of registers the library may write grows from 3006–3008 to 3006–3008, 3060, and 3061.
- CLI `gobluetti-ble`: `set <name> power off`, `set <name> screen 30s|1m|5m|never`, and the new
  state lines.
- README (both languages): new readings and controls, and what was checked on a real station.
- Not included: register 3031–3033 (device clock), other models, retries.

No existing identifier changes; every API change is an addition. A consumer that compares whole
`State` values with `==` still compiles, but `State()` now makes three BLE requests and fails if
any of them fails.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ble-legacy`: Station state (more registers and fields), Output switches (power off, screen
  sleep, wider write allow-list).
- `ble-cli`: Commands (two new `set` forms), Output (new lines), One command per run (any `set`
  form, not only switches).

## Impact

- Code: `ble/conn.go`, `ble/doc.go`, `ble/cmd/gobluetti-ble/main.go`, their tests.
- API: additions to module `github.com/Niord/gobluetti/ble` (new `State` fields, types `ACMode`
  and `ScreenSleep`, methods `PowerOff` and `SetScreenSleep`). Released with a minor `ble/v0.x`
  tag. The root cloud module is untouched.
- Dependencies: none added.
- Wire: one more read per `State()`, and two new write frames that only run when the caller asks.
- Pull request #1 is closed with an explanation; its author is credited as co-author of the
  commit.
