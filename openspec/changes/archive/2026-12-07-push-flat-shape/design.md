# Design

## Context

`parseUpdate` (`watch.go`) decodes `data.message` into a map and reads `deviceSn`, `messageType`
and `payload` from it. A body without `data.message.deviceSn` yields no update, so a flat-shape
account gets nothing (see proposal.md - Why).

What is known about the flat shape comes from upstream reports, not from a capture of ours:

- bluetti-official/bluetti-home-assistant issue #171 and PR #219 (open, 2026-11-26): `deviceSn` at
  `data.deviceSn`, `"message": "OK"` at the top level, `res["data"]["message"]` raises `KeyError`,
  so `data` has no `message` key.
- bluetti-community/bluetti-home-assistant `models.py` at `8966372`: `_device_sn` reads
  `data.message.deviceSn`, then `data.deviceSn`; `_realtime_payload` reads `messageType` and
  `payload` from `data.message` when it is an object, otherwise from `data`. Its docstring says the
  cloud moved from the flat shape to the nested one and some accounts stayed on the flat one.

The archived change `2026-10-24-push-state` left the flat shape out because neither the pinned
upstream nor our captures used it, and `push_test.go` pins that with the case "old flat shape"
(no update). The reports above are the evidence that was missing; this change reverses that
decision and turns the case around.

Our recorded fixtures (`testdata/push/realtime-*.json`) are nested and also carry
`"message": "OK"` at the top level, so the top-level `message` does not tell the shapes apart;
only `data.message` does.

## Goals / Non-Goals

**Goals:**
- Read the flat shape into the same `Update` as the nested one.
- Keep every nested-shape result unchanged.

**Non-Goals:**
- Other differences in the flat shape (field names inside `payload`, extra keys). None are
  reported; if they exist, they are a later change backed by a capture.
- Any change to frames sent, reconnects, liveness or logging.

## Decisions

1. **One body, chosen once.** If `data.message` is a JSON object with a non-empty string
   `deviceSn`, read all three parts from it; otherwise read them from `data`. The community fork
   picks the serial number and the payload separately, so a body with
   `data.message = {"messageType":...}` and `data.deviceSn` would mix the two. Choosing one body
   keeps the parts consistent and is no larger in code. Alternative: probe each part in both
   places, as the fork does; rejected for the mixing above.
2. **Nested first.** When both places hold a serial number, the nested one wins, matching PR #219
   and the fork, and keeping every body that works today unchanged.
3. **Deviation from the pinned upstream.** `f2733a4` reads only the nested shape. We follow PR #219
   and the fork instead, because the pinned behavior loses every push on affected accounts. When
   PR #219 (or an equivalent) is merged, re-pin and drop this note.
4. **Tests derive the flat body.** No flat push was captured, and `testdata/push/` holds scrubbed
   recordings only. The test moves the `data.message` object of `realtime-main` into `data` and
   requires the same `Update` as the nested original, which covers all 79 payload keys without a
   made-up fixture. Small inline bodies cover the edge cases in the spec.

## Risks / Trade-offs

- [The real flat body differs from the reports, e.g. `payload` elsewhere] → The serial number
  still produces an update (`Watch` works); only fields and values would be missing. Fix on the
  first capture.
- [A non-device notification on the account topic carries `data.deviceSn`] → It already would
  produce an update in the nested shape; the callback contract (a serial number, maybe no values)
  is unchanged.

## Migration Plan

None: no API change. Released in the next minor version; the changelog in the release notes
names the fix.
