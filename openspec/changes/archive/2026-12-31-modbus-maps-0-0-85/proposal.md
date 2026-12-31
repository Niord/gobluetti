# Proposal

## Why

Package `modbus` embeds the register maps of bluetti-registers 0.0.83. Releases 0.0.84 and 0.0.85
correct them from reads of real stations. The main correction: a Balco 500 does not serve 15
fields that our map lists, so today we return values such as "battery 0 %" and "idle" for a
station that is charging, and the caller cannot tell them from real readings.

## What Changes

- The embedded maps move to bluetti-registers 0.0.85. Only two maps differ.
- **BREAKING** for `balco500`: 15 fields are no longer offered: `g_i_p_local`, `ac_o_p_local`,
  `g_i_e_local`, `ac_o_e_local`, `d_self_consumption`, `g_1_i_c`, `ac_1_o_c`,
  `d_num_battery_packs`, `b_soc_total`, `b_soh_total`, `b_status`, `b_time_to_full_total`,
  `b_time_to_empty_total`, `b_time_to_full`, `b_time_to_empty`. Asking for one by name fails
  with the unknown-field error. `b_soc` and `b_soh` stay, and give the state of pack 1.
- `ac200l` gains the grid voltage `g_1_i_v` (50236, V). It has been read on an AC200PL only, so it
  is optional: a station that answers with exception 2 is read without it.
- The warning code E127 (grid not connected) is named. It was reported as `bit 14`.
- Both READMEs name the new release, and say where to read the Balco 500's battery level.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `modbus-tcp`: "Supported models" names release 0.0.85; "Optional fields" adds the AC200L grid
  voltage; "Enum decoding" gets an E127 scenario; a new requirement lists the Balco 500 fields
  that are not offered.

## Impact

- Code: `modbus/maps/ac200l.json`, `modbus/maps/balco500.json`, `modbus/maps/README.md`,
  `modbus/maps.go`, the release named in `modbus/doc.go`.
- Tests: `modbus/maps_test.go`, `modbus/conn_test.go`, the bluetti-modbus comparison fixture and
  `plans.golden`.
- API: no exported identifier changes. The set of readings changes for `balco500` and `ac200l`.
- On the wire: a Balco 500 is no longer asked for the removed registers; an AC200L full read sends
  one more request.
- Dependencies: none.
