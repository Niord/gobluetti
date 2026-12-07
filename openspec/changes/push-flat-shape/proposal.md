# Proposal

## Why

The cloud sends device notifications in two shapes. In the nested shape, which `Watch` reads
today, `deviceSn`, `messageType` and `payload` are under `data.message`. In the flat shape they
sit directly in `data`, and `data` has no `message` object. Accounts that get the flat shape have
been reported since September 2026 on the AC200L, AC300, AC500, Elite 100 V2, Elite 200 V2 and
PR30V2 (upstream bluetti-official/bluetti-home-assistant issue #171). On those accounts `parseUpdate`
finds no serial number and drops every push. The session stays connected, so `Watch` and
`WatchUpdates` report nothing and never recover.

The official integration at our pinned commit `f2733a4` has the same bug. A fix is proposed
upstream (PR #219, open), and the community fork already ships one
(bluetti-community/bluetti-home-assistant, `models.py`: `_device_sn`, `_realtime_payload`).

## What Changes

- `Watch` and `WatchUpdates` accept a notification in either shape. When `data.message` is an
  object with a serial number, it is read as today. Otherwise `deviceSn`, `messageType` and
  `payload` are read from `data`.
- A flat notification yields the same `Update` (serial number, type, time, fields, values) as the
  nested one with the same content.
- Nothing else changes: the same STOMP frames, no new requests, no exported API change.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cloud-watch`: "Change notifications" and "Push body" accept the flat shape as well as the
  nested one; a new requirement "Notification shapes" says how a body's shape is chosen.

## Impact

- Code: `parseUpdate` in `watch.go`; tests in `push_test.go` and `watch_test.go`. No new fixture
  file: there is no captured flat push, so the tests derive the flat body from `realtime-main`.
- API: no exported identifier or signature changes. Callers on flat-shape accounts start getting
  updates where they got none.
- Upstream: deviates from the pinned commit `f2733a4` and follows the unmerged PR #219 and the
  community fork; recorded in `design.md`.
- Dependencies: none.
