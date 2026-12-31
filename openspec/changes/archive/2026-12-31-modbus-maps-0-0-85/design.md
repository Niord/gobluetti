# Design

## Context

The maps are embedded unchanged and every correction lives in `modbus/maps.go` with its source
(archived change `2026-12-04-modbus-tcp-read`). `TestMatchesBluettiModbus` compares each field with
a fixture generated from the bluetti-modbus profiles; `plans.golden` pins the requests.

Sources for this update:

- bluetti-registers 0.0.85, commit `c9ece50`. Compared with 0.0.83 field by field: `ac200l` +1,
  `balco500` −15, the other ten maps identical, no field changed in place.
- bluetti-modbus 0.83.0, commit `f219f00`: the same two profiles, `_OPTIONAL_FIELDS["AC200L"]`,
  and E127 in `enums/inverter_warning.py`.
- Evidence: bluetti-registers #68 (one Balco 500, 80 reads next to the BLUETTI app) and #48 (one
  AC200PL, checked against a separate voltmeter).

## Goals / Non-Goals

**Goals:**
- Stay an unmodified copy of a named bluetti-registers release.

**Non-Goals:**
- The pack summary at unit 250. A Balco 500 answers it, but requests to unit ids other than 1 and
  the confirmed pack ids are out of scope (an AC500 froze), and an Apex 300 answers there with the
  filler `0xAAAA`. Reading it is a separate scope decision.
- `poll_blocks()` and `raw_capture.py` of bluetti-modbus: tools for contributors to the maps.
- Writing.

## Decisions

1. **Remove the Balco 500 fields without a deprecation period.** The alternatives are to keep them,
   which keeps returning false readings, or to return them flagged, which adds API for values
   nobody can use. A failed read by name is visible; a battery at 0 % is not. The module is v0.
2. **`b_soc_total` is not aliased to `b_soc`.** They mean different things once a Balco 500 has
   expansion packs. The READMEs say to read `b_soc` instead.
3. **`g_1_i_v` is optional on `ac200l`.** It was read on an AC200PL only, both products share the
   map, and the AC200L answers an unserved address with exception 2. This reuses `optionalFields`.
4. **E127 is one more bit in the existing function.** `113 + bit` already gives 127 for bit 14.
   BLUETTI's table marks the bit reserved; the name comes from the BLUETTI app.
5. **Update the comparison fixture from the new profiles, not from our maps.** Otherwise the test
   would compare the maps with themselves. The file is renamed after the new commit.

## Risks / Trade-offs

- [The Balco 500 evidence is one station with one pack, without PV] → The fields that could not be
  checked (`g_o_e_local`, the PV `_local` ones) stay, as upstream.
- [A caller polls a removed field by name, and the whole read fails] → The error names the field
  and nothing is sent. The commit message and release notes list the 15 names.
- [No check on a real AC200L or Balco 500 by us] → State it in the final report.
