# Design

## Context

See proposal.md for the motivation. Sources, pinned:

| Source | Licence | Commit | What we take |
|---|---|---|---|
| bluetti-community/bluetti-registers, `modbus-tcp/*.json` | MIT, (c) 2026 Patrick762 | release `0.0.83` (`3f0707a`) | the 12 register maps, embedded as data. Its README asks consumers to pin a release tag, never `main` |
| bluetti-community/bluetti-modbus, `import.py`, `fields/custom_fields.py`, `base_devices/bluetti_device.py`, `devices/battery_pack.py`, `enums/`, `modbus/read.py` | MIT, same holder | `e64f0e0` (built from registers 0.0.83) | everything the JSON does not say: read planning per model, width and decoding corrections, the Balco pack-current reference, optional fields, pack unit ids, the S Meter fresh connection, and the option lists of every enum field (`enums/*.py`) |
| bluetti-official/bluetti-modbus-tcp-slave, register list xlsx and issues #6, #9, #12, #13, #16 | none (reference only) | `cee4c98` | protocol facts: function codes, little-endian word order, unit ids 1/41+/250; real-device behavior |
| `../bluetti_apk_diz/notes/frames.md`, `batteries.md` (our notes on the BLUETTI app 3.1.5) | ours | — | cross-check only: the app reads an internal "V2" register map through the cloud's MQTT tunnel, never over Modbus TCP |

The Modbus TCP server on the station's IoT module translates the public register space
(50000–57999) into the station's internal register map. A write to 57001 is acknowledged at 2011,
which is the app's internal V2 address of the AC switch (issue #9; `frames.md` §9). Internal
addresses are refused over Modbus TCP, so the app's map does not give extra fields here. It does
confirm the field semantics.

Real-device probe, Apex 300, IoT 8026.17, ARM 2204.17, DSP 2174.18, four B300K packs, on battery,
read-only, 2026-12-03:

| Request | Result |
|---|---|
| unit 1, 50002–50019 | 527 W AC out (app ≈ 527 W); 50012 `15C4 0000` = 557.2 kWh; read as one request without error |
| unit 1, 50200–50215 | `PA030` (string_swapped); ARM `5D01 0003` = 2204.17 |
| unit 1, 51001–51008 | 51001 = 0 although four packs are attached; 53.00 V, 81 % (app 81 %), status 2 (discharging); 51007 = 51008 = 1782 min (app shows 1 d 6 h 24 m) |
| unit 250, 51001–51008 | garbage (`4AAA AAAA AAEE …`), not a summary |
| units 41–45, 51200–51224 | every register 0, serial included: no pack is served there (also not at 42+, the app's `41 + packId` formula) |
| unit 1, 51200–51224 | the built-in pack: type `PA030`, 52.99 V, 1.4 A, 67 %, SOH 96 %, 81 cycles, 51224 = 72 (32 °C with offset −40, unconfirmed). The `pa030` map declares only part of this block |
| after each step | port 502 still answers, and unit 1 still reads correctly |

No serial number is stored from this probe.


## Goals / Non-Goals

**Goals:**
- A general-purpose library: every field the community maps declare, on all 12 models, decoded the
  way owners confirmed on real hardware, with no assumptions taken from one owner's station.
- Never send a request that is known to hang, freeze, or corrupt a model: no unserved addresses, no
  block reads where only single-field reads are proven, no foreign unit ids, no writes.
- Cheap polling for consumers that need a few values often: read a chosen subset of fields.
- Test protocol, planning, and decoding without a station, against an in-process fake server built
  from the embedded maps and the probe.

**Non-Goals:**
- Typed per-model structs. Twelve models with 23–168 fields each are served as named readings.
- Background polling, reconnects, model auto-detection, network discovery (see decision 10).
- Writes, the station web page's WebSocket API, and the app's internal V2 map.

## Decisions

### 1. A subpackage of the root module: `github.com/Niord/gobluetti/modbus`

It needs only the standard library (`net`, `encoding/binary`, `encoding/json`, `embed`, `math`),
so it lives in a subpackage of the root module rather than in a nested module like `ble`. Consumers
who do not import it compile none of it, and `go.mod` does not change. It is not part of the root
package, because the root package is "the cloud client" (CLAUDE.md layout rule).

- Alternative: a nested module. Rejected: a separate tag and CI run, with no dependency to isolate.
- Alternative: sharing Modbus code with `ble` (RTU over BLE). Rejected: they share only "function
  03 plus big-endian words", and sharing would couple the two modules.

### 2. Register maps embedded as data, corrections in code

The 12 `modbus-tcp/*.json` files of bluetti-registers release `0.0.83` are copied to `modbus/maps/` unchanged, with the MIT notice, and loaded with `go:embed` and
`encoding/json` once, on first use. bluetti-modbus `e64f0e0` builds its profiles from the same
release.

The JSON is not enough on its own. A comparison of every field with the profiles bluetti-modbus
generates showed what its `import.py` adds. We port that as one Go table per concern, each entry
with a comment naming its source:

| Concern | Models | Source |
|---|---|---|
| one request per field | ac200l, ac240, ac300, ac500, balcotrans, ep500p, pa030 | `ISOLATED_RANGE_DEVICES` |
| maximum registers per request | balco260 20, fp 20, others 50 | `MAX_SPAN_OVERRIDES`, `max_span` |
| `b_i_e`, `b_o_e` are 32-bit (the map says 1 register; the official list says 2) | all that have them | `get_type` |
| `pv_dc_count` / `pv_ac_count` are the low / high nibble of 50267 | all that have them | `NIBBLE_FIELDS` |
| `d_status` is bit 2 | smeter | `BIT_FLAG_FIELDS` |
| `b_c` is \|raw − 30000\| × 0.1 A, raw 0 is no value | balco260, fp (not balco500, ep2000) | `REFERENCE_OFFSET_CURRENT_*` |
| optional field, read alone, dropped on exception 2 | balco260 57020 | `_OPTIONAL_FIELDS` |
| option lists of the 10 options the maps use; `schemas/enums.json` is keyed by title, lacks five of them, and gives `ups_working_mode` other codes than units confirm | all | `enums/*.py` |
| pack unit ids: packs 2–6 at 41–45; FridgePower packs 1–6 at 41–46 | balco260, balco500, fp | `battery_pack.py` (`MAX_BATTERY_PACKS` = 5 expansion packs) |
| a fresh connection per read | smeter | `read.py` |

One deliberate difference: bluetti-modbus reads the EP2000's 2-register signed and unsigned fields
(`g_1_p_active`, `d_export_limit`, and others) as their low 16 bits only, because nobody has checked
the full width on a real unit. We decode the width the map and the official list give (32-bit, least
significant word first). For any value that fits in 16 bits the two agree, and for a larger value
only the 32-bit decode is right.

Updating the embedded maps means copying a new release, rerunning the comparison with bluetti-modbus,
and recording both versions. A new or renamed field changes what consumers see, so the update goes
through OpenSpec.

- Alternative: hand-written Go tables per model. Rejected: about 800 fields to transcribe, and
  every community fix would need a manual port.
- Alternative: fetching the JSON at run time. Rejected: network access and a moving target.

### 3. Exported API

```go
var (
    ErrUnsupportedModel = errors.New("modbus: unsupported model")
    ErrNotSupported     = errors.New("modbus: not supported by this model")
    ErrNoPack           = errors.New("modbus: no battery pack reporting")
)

type Model struct {
    ID       string   // "pa030"
    Products []string // ["Apex 300"]
}

func Models() []Model

func Dial(ctx context.Context, address, model string) (*Conn, error) // "host" or "host:port"
func (c *Conn) Read(ctx context.Context, fields ...string) ([]Reading, error) // no names: all fields
func (c *Conn) Pack(ctx context.Context, n int) ([]Reading, error)
func (c *Conn) Close() error

type Reading struct {
    Name    string  // bluetti-registers field name, e.g. "ac_o_p_total"
    Address int     // first register
    Value   float64 // numbers after scale and offset; enum code; bool 0/1
    Text    string  // string, version, and enum option names; "" otherwise
    Unit    string  // "W", "kWh", "%", ... or ""
}

type ExceptionError struct{ Function, Code byte } // a Modbus exception answer
```

The cloud API also exposes values by name, so `[]Reading` follows that style. A serial number is a
`Value` (uint64 fits a float64 only up to 2^53), so it is also given in `Text` as decimal digits.

The model is the caller's choice, as in the community integration. The device-type strings at
50200 are known for only a few models, two products share each of two profiles, and the S Meter has
no such register. Guessing would read the wrong map, and on an AC500 a wrong guess can freeze the
server. `Models()` gives product names, so a user can find their id.

`Read` with field names exists because a full read is up to about 70 requests on the isolated
models. A consumer that polls power every 15 s should send 2–3 requests, not 70.

### 4. Request planning

For each model the planner builds the requests once, from the embedded map and the table above:

- isolated models: one request per field, exactly its registers;
- other models: fields sorted by address, joined while their registers are contiguous and the
  request stays within the model's span; never joined across a register that belongs to no field
  (#16: a multi-register read that touches an unserved address gets no reply on Balco 260; the
  FridgePower settings block timed out this way, hassio-bluetti-modbus #127);
- optional fields get their own request.

A subset read uses the same plan and sends only the requests that contain a requested field. The
community bridges gaps of up to 5 registers on the Balco and EP2000 data areas. We never bridge:
it costs a few requests and removes a whole class of silent failures.

### 5. One connection, one request at a time, no retries

A mutex serializes requests. Each request has a 5 s deadline, bounded by the context. The library
never retries and never reconnects by itself, because rapid reconnects exhausted a station's
socket pool (bluetti-registers README). Any failure except a Modbus exception closes the
`net.Conn`: Modbus TCP has no resynchronisation, and a late answer would otherwise be read as the
next one. The caller dials again. The package doc recommends one `Conn` per station, polled at
about 15 s, like the community integration, and warns that some stations accept only one client
at a time. Transaction ids are a `uint16` counter from 1.

`smeter` is the exception: `Conn` keeps the address and dials, reads, and closes on every `Read`
(#13, fixed in S Meter firmware 300510150 but not yet released to every unit).

### 6. Decoding

The spec's decoding requirements state the rules, following bluetti-modbus `custom_fields.py` and
the official list. Two points matter:

- multi-register numbers are least significant word first. The official list says so, and the
  probe confirms it (`15C4 0000` = 557.2 kWh). Strings are per register, so they are not affected;
- `string` vs `string_swapped` is per field in the maps (Balco: low byte first; AC500 and Apex
  300: high byte first).

Fault and warning fields are bit sets spread over 4–5 registers. Their reading names every set
bit (for example `E113 E120`), as bluetti-modbus does with `IntFlag`.

### 7. Battery packs only where the unit ids are confirmed

The official list puts each expansion pack at its own unit id (41 and up) and a summary at 250. On
a Balco 260 that was confirmed with three packs (#6). On other models the evidence goes the other
way:

- AC500: any unit id other than 1 freezes Modbus TCP until a power cycle (#16).
- Apex 300: units 41–45 answer zeros, serial included, and unit 250 answers garbage (our probe).

So `Pack` is enabled only for `balco260`, `balco500`, and `fp`, and refuses the rest without
sending anything. Adding a model needs a real-device check and an OpenSpec change. The summary at
unit 250 is not used: it is confirmed only on the Balco 260, and its fields duplicate the station
read.

### 8. Testing

A fake Modbus TCP server in the test files serves a register image per model: the probe values for
`pa030`, synthetic values elsewhere. It records every frame it receives, and can be scripted to
send an exception, a wrong transaction id, a short byte count, silence, or a closed socket. Tests
for the timeout use `testing/synctest` over `net.Pipe`. A table test runs the planner over all 12
embedded maps and checks the rules of decision 4 for every model. A golden test pins the plan, the
widths, and the decoder kind for every field of every model, so that a map update shows its effect
as a diff.

### 9. CLI `cmd/gobluetti-modbus`

`gobluetti-modbus models` and `gobluetti-modbus [-timeout 30s] [-pack n] [-fields a,b] <model>
<host>`, in the `run(ctx, args, stdout, stderr)` shape of the other commands. Serial readings are
left out of the output, so it can be pasted into bug reports. A refused connection says that Modbus
TCP may be off and where to turn it on.

### 10. Found in the community and the app, left for later

Each of these is real and useful, but it is either a separate decision or an unofficial interface:

- **Writes** (next change): the writable fields per model and the ones confirmed on hardware
  (`import.py` `WRITABLE_FIELDS_ONLY` and its comments); value ranges; acknowledgements at internal
  addresses (official #9; bluetti-modbus `_INTERNAL_WRITE_ADDRESS`, which match the app's V2
  addresses in `bluetti_apk_diz/notes/frames.md` §11, so the app helps fill the gaps there); the
  read-back delay (a Balco 260 serves the old value for a moment).
- **The station web page's WebSocket API** (`ws://<host>/ws`, unofficial; hassio-bluetti-modbus
  `web_page.py`, `smeter_ws.py`): whether Modbus TCP is enabled or encrypted, Wi-Fi signal, whether
  the station is connected to the BLUETTI cloud, and the IoT firmware with the newest offered. It is
  useful for diagnosing "why does port 502 refuse", but it needs a login (`admin`) and can carry
  Wi-Fi secrets. That makes it a separate capability with its own privacy rules.
- **mDNS discovery**: Balco 260, Balco 500 and S Meter announce `_bluetti._tcp` (the Transfer Hub
  `_http._tcp` as "Bluetti HEMS"). The standard library has no mDNS client, so this is a separate
  change.
- **The BLE maps in bluetti-registers** (`bluetooth/*.json`, 27 models): candidates for more legacy
  stations in our `ble` module, where they are unencrypted. That belongs to `ble-legacy`.
- **From the app (`bluetti_apk_diz`)**: the internal V2 map is not served over Modbus TCP (internal
  addresses are refused), and per-pack data for the Apex 300 comes only through the cloud MQTT tunnel
  or encrypted BLE. Both need the app's identity or keys, which CLAUDE.md excludes. The app's field
  semantics serve as a cross-check, and its V2 addresses help the writes change. The app does not use
  the local Modbus TCP or web page at all.
- **Cloud side, seen in pybluetti and the community HA integration**: `ha/v2/devices`, more gateways
  (`gwde`, `gwpry`), and the `getDeviceLastAlive` workaround for the current cloud fault. They belong to
  the cloud capabilities, not to this change.

## Risks / Trade-offs

- [Modbus TCP has no authentication; enabling it lets anyone on the LAN write the station] → This
  package only reads, but enabling the server creates the exposure. The README says so and
  recommends a password on the station's web page and keeping the station off guest networks.
- [The maps are community work, confirmed per model on a few units] → They are embedded at a
  pinned release. Values the official list and real units disagree on (#12: EP2000 grid sign, pack
  temperature, energy totals at 0) are served as the map decodes them, and the README links the
  known differences.
- [Up to about 70 requests per full read on isolated models, several seconds on Wi-Fi] → Subset reads
  keep frequent polling cheap. Joining fields on isolated models needs a probe per model first.
- [Firmware updates add or remove Modbus TCP, fields, or the web page] → A refused or silent field
  fails the read with its address, which points at the cause. Only Balco 260 57020 is optional so
  far. Others are added as they are reported.
- [Model ids come from bluetti-registers file names (`fp`, `pa030`, `ep500p`)] → They are kept as
  they are, so a consumer can follow community reports. `Models()` and the README give product names.
- [On the Apex 300, 51001 reads 0 with four packs, and 51007 equals 51008; on the EP2000, 51007
  also equals 51008 (#12)] → Served as read. The README notes that the pack count and the two time
  estimates are not reliable on these models.

## Migration Plan

This is a new package, so nothing migrates. It ships in the next root-module tag, after the
read-only real-device check on the Apex 300. Rollback: remove the package before tagging. After
tagging, removal is a behavior change.
