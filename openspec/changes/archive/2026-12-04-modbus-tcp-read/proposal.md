# Proposal

## Why

Since 2026-11-28 the BLUETTI cloud answers `deviceStates` with every power at 0 W while the
battery percent stays live. The websocket delivers no notifications, and the BLUETTI app keeps
showing live values (upstream bluetti-home-assistant #221, #222; bluetti-community
bluetti-home-assistant #123). This library cannot fix that, because the zeros are already in
the cloud's answer.

Many BLUETTI stations serve plain Modbus TCP on the home network once the owner enables it on
the station's web page. That route does not touch the cloud, and it carries more data than the
cloud API: per-phase grid and load values, PV strings, energy totals, firmware versions, and on
some models each battery pack. BLUETTI publishes an official register list
(bluetti-official/bluetti-modbus-tcp-slave, the "Cassandra" protocol). The community has
confirmed per-model register maps for 12 devices on real hardware and publishes them under MIT
(bluetti-community/bluetti-registers, bluetti-community/bluetti-modbus). On 2026-12-03 an Apex
300 read over Modbus TCP matched the BLUETTI app.

Scope decision (2026-12-03): plain, unencrypted Modbus TCP is allowed for every station that
serves it. The station's "Crypt Enable" mode is out of scope for the same reason as encrypted
BLE: it is undocumented. This change only reads. Writes come in a separate change.

## What Changes

- New package `github.com/Niord/gobluetti/modbus` in the root module, standard library only.
  It connects to a station's Modbus TCP port and reads every field the register map declares
  for the given model, or a chosen subset for frequent polling. It never writes.
- Supported models are the 12 device profiles of bluetti-registers: AC200L (also AC200PL),
  AC240 (also AC240P), AC300, AC500, EP500Pro, EP2000, FridgePower, Apex 300, Balco 260,
  Balco 500, Balco Transfer Hub, and S Meter. The register maps of bluetti-registers release
  0.0.83 are embedded in the package, so a consumer needs no network access to the maps.
- Per-model behavior found on real hardware is ported from bluetti-modbus: which models need one
  request per field and how many registers the others take at once, the decoding corrections the
  maps do not carry, fields that some firmware does not serve, the battery-pack unit ids of the
  Balco and FridgePower families, and the S Meter's one-read-per-connection workaround.
- Battery packs, one at a time, on the models where the pack unit ids are confirmed (Balco 260,
  Balco 500, FridgePower).
- New CLI `gobluetti-modbus`: `models` (ids with product names), and
  `[-timeout d] [-pack n] [-fields a,b] <model> <host>` to print one read.
- README (both languages): a "Local Modbus TCP" section covering supported models, how to enable
  Modbus TCP on the station (Crypt Enable off), and the LAN exposure, since the server has no
  authentication. `openspec/config.yaml` context: mention local Modbus TCP.
- `LICENSE`: add the bluetti-community MIT notice (Copyright (c) 2026 Patrick762).

Not included (design.md, decision 10): writes of any kind, the encrypted mode, the station web
page's WebSocket API, mDNS discovery, automatic model detection, battery packs on models without
confirmed pack unit ids (the Apex 300 among them), and a common interface across cloud, BLE, and
Modbus TCP.

## Capabilities

### New Capabilities

- `modbus-tcp`: connecting to a station's local Modbus TCP server and reading the fields of its
  model's register map, including battery packs where supported.
- `modbus-cli`: the `gobluetti-modbus` command-line tool built on `modbus-tcp`.

### Modified Capabilities

None. The cloud and BLE requirements do not change.

## Impact

- New directories `modbus/` (library, embedded register maps, tests) and `cmd/gobluetti-modbus/`.
- No new dependency: `go.mod` and `go.sum` stay unchanged. Consumers who do not import the
  package compile none of it.
- CI: no workflow change, because the existing steps cover `./...` of the root module.
- Exported API: the root package does not change. The new package's exported API, the model
  names, and the field names (taken from bluetti-registers) become a contract from its first
  tagged release. Updating the embedded register maps changes the fields consumers see, so it
  is a behavior change.
