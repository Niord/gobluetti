# gobluetti

[🇬🇧 English](./README.md) | [🇺🇦 Українська](./README_uk.md)

A Go library for monitoring and controlling BLUETTI power stations through the BLUETTI cloud,
and for reading them locally over Modbus TCP.

It is a Go port of the cloud part of the official
[BLUETTI Home Assistant integration](https://github.com/bluetti-official/bluetti-home-assistant),
without any Home Assistant dependencies. This is an unofficial project, not affiliated with BLUETTI.

> **Status: v0, before a stable API.** Login, device list and state, commands, and real-time
> change notifications work and were checked against a real account. Until v1.0.0 the API may
> change between minor versions, so pin a version.

## Scope

- **Cloud.** The library talks to the BLUETTI cloud with your BLUETTI account
  (OAuth2). It needs internet access, and the station must be online in the BLUETTI app.
- **Bluetooth only for legacy stations,** in a separate module (see below).
- **Local Modbus TCP, read only,** for stations that serve it, in the package `modbus` (see below).
- Supported stations are the ones marked "Cloud Control" in the
  [upstream support table](https://github.com/bluetti-official/bluetti-home-assistant#-power-station-support-list),
  for example AC300 and Apex 300 (AP300).
- Features follow upstream: device list, state (battery SOC, PV, grid, AC and DC power),
  AC/DC output switches, ECO modes, work mode, and live updates.

## Bluetooth (legacy stations)

The separate module `github.com/Niord/gobluetti/ble` reads and switches **legacy** stations over
Bluetooth Low Energy, without the cloud and without an account. Supported: the AC200M family,
which includes the AC200MAX. These stations speak plain Modbus over BLE with no encryption. The
protocol and register map come from [bluetti_mqtt](https://github.com/warhammerkid/bluetti_mqtt) (MIT).

- Readings: input and output power, total generation, battery percent and voltage, ARM and DSP
  firmware, AC mode, voltage, current, and frequency, DC input voltage and current, screen sleep,
  AC/DC output state, and **each battery pack** separately (voltage, percent, 16 cell voltages).
- Controls: AC output and DC output on/off, screen sleep (30s, 1m, 5m, never; the screen only,
  not the station), and power off (shuts the whole station down).
- It is a separate Go module, so cloud-only users do not pull in its Bluetooth dependencies.
- Checked on an AC200MAX: reading the state and packs, switching an output, setting the screen
  sleep, and powering off.
- Legacy stations have no Bluetooth pairing or password: anyone within radio range can connect with any BLE tool, including the BLUETTI app. This is the station's protocol, not something the library adds or can prevent.
- `state` shows pack slots (3 on the AC200MAX), not connected packs; `pack` on an empty slot reports that no pack is connected.

```bash
go install github.com/Niord/gobluetti/ble/cmd/gobluetti-ble@latest
gobluetti-ble scan                         # lists stations nearby
gobluetti-ble state AC200M<serial>
gobluetti-ble pack AC200M<serial> 1        # selects pack 1 on the station, takes ~10 s
gobluetti-ble set AC200M<serial> ac off    # switches real power
gobluetti-ble set AC200M<serial> screen 5m # screen turns off after 5 minutes
gobluetti-ble set AC200M<serial> power off # shuts the station down
```

On macOS, give the terminal Bluetooth access (System Settings → Privacy & Security → Bluetooth).

Newer models (Apex, Elite, AC180, and others) encrypt their BLE link. The official integration
does that in a closed native library that it downloads at runtime, built for Linux and CPython
only. Community re-implementations depend on keys extracted from the BLUETTI app. We do not ship
those keys or tie the library to a binary blob, so encrypted models are supported through the
cloud only. For them, look at [bluetti-bt-lib](https://github.com/Patrick762/bluetti-bt-lib) (Python).

## Local Modbus TCP

The package `github.com/Niord/gobluetti/modbus` reads stations over their **local Modbus TCP
server**: no cloud, no account, and it keeps working when the BLUETTI cloud does not. It only
reads. The register maps are those of
[bluetti-registers](https://github.com/bluetti-community/bluetti-registers) release 0.0.85 (MIT),
embedded in the package, and the per-model behavior owners found on real units is ported from
[bluetti-modbus](https://github.com/bluetti-community/bluetti-modbus) (MIT).

| Model id | Products | Modbus TCP since IoT firmware | Battery packs |
|---|---|---|---|
| `ac200l` | AC200L, AC200PL | 9041.15 | — |
| `ac240` | AC240, AC240P | 9041.17 | — |
| `ac300` | AC300 | 9041.17 | — |
| `ac500` | AC500 | 9041.17 | — |
| `balco260` | Balco 260 | 50012.01.17 | packs 2–6 |
| `balco500` | Balco 500 | 50012.01.17 | packs 2–6 |
| `balcotrans` | Balco Transfer Hub | 30052.01.17 | — |
| `ep2000` | EP2000 | 9052.30, with VPP enabled | — |
| `ep500p` | EP500Pro | 9041.17 | — |
| `fp` | FridgePower | 10010.01.12 | packs 1–6 |
| `pa030` | Apex 300 | 8026.14 | — |
| `smeter` | S Meter | 30051.01.06 | — |

Readings are named as in the register maps, for example `ac_o_p_total` (AC output power, W) or
`b_soc_total` (battery percent). A read returns every field of the model, or only the ones you
name.

### Turning Modbus TCP on

The server is off by default. Open the station's own web page (`http://<station IP>`; the IP is
on the network page of the BLUETTI app), sign in as `admin` with the station's Bluetooth password
from the app (blank if you never set one), then **Settings → Modbus TCP**: Enable on, port 502,
**Crypt Enable off** (the encrypted mode is not supported), and save. Give the station a fixed IP
in your router. On an EP2000 port 502 opens when VPP is enabled in the BLUETTI app instead. On an
Apex 300 with IoT 8026.14, the page may be reachable only through the station's own Wi-Fi access
point (`192.168.8.1`).

**The Modbus TCP server has no authentication.** Once it is on, anything on your local network
can read the station and switch its outputs. Set a password for the web page in the app, and do
not put the station on a guest or untrusted network.

### Use

```go
conn, err := modbus.Dial(ctx, "192.168.1.50", "pa030") // host or host:port; the model from the table
if err != nil {
	return err
}
defer conn.Close()

rs, err := conn.Read(ctx, "ac_o_p_total", "b_soc_total") // no names: every field
for _, r := range rs {
	fmt.Println(r.Name, r.Value, r.Text, r.Unit) // ac_o_p_total 527  W
}
```

```bash
go install github.com/Niord/gobluetti/cmd/gobluetti-modbus@latest
gobluetti-modbus models                                   # ids and products
gobluetti-modbus pa030 192.168.1.50                       # every field, serial numbers left out
gobluetti-modbus -fields ac_o_p_total,b_soc_total pa030 192.168.1.50
gobluetti-modbus -pack 2 balco260 192.168.1.60            # one battery pack
```

- Keep one connection per station and poll it, at about 15 seconds; some stations accept only
  one client at a time. A full read is up to about 70 requests on models that must be read field
  by field, so name the fields you poll often.
- A failed request closes the connection, and the library never retries or reconnects by itself.
  Dial again, but not in a tight loop: rapid reconnects have exhausted a station's sockets.
- Battery packs are read one at a time where their addresses are confirmed (table above). On
  other models the library refuses the request without sending it: a request to an unexpected
  unit id stops Modbus TCP on the AC500 until a restart. On an Apex 300 the expansion packs are
  not served over Modbus TCP at all.
- The maps are community work, checked on a few units per model. Known differences from
  BLUETTI's own register list are tracked in
  [bluetti-modbus-tcp-slave](https://github.com/bluetti-official/bluetti-modbus-tcp-slave/issues)
  (for example on the EP2000: grid power sign, pack temperature, energy totals that read 0). On the
  Apex 300 `d_num_battery_packs` reads 0, and on the Apex 300 and the EP2000 the time-to-full and
  time-to-empty registers carry the same value.
- On a Balco 500 read the battery percent from `b_soc`: it does not serve `b_soc_total`, so the
  library does not offer that field there.

## Requirements

- Go 1.26 or newer.
- A BLUETTI account with the station added in the BLUETTI app.
- One dependency: `golang.org/x/net` from the Go team, for the websocket only.

## Installation

```bash
go get github.com/Niord/gobluetti
```

## Logging in

Every call needs an OAuth2 token for your BLUETTI account. There are three ways to get one.

**Command line, for headless services.** Run the login on a machine with a browser and copy
the token file to the server:

```bash
go run github.com/Niord/gobluetti/cmd/gobluetti-login@latest -o token.json
# later, renew a stored token without a browser:
go run github.com/Niord/gobluetti/cmd/gobluetti-login@latest -refresh token.json
```

**From Go, on a machine with a browser.** `LoginLocal` listens on `127.0.0.1`, waits for the
browser to come back from the BLUETTI login page, and returns the token:

```go
var auth gobluetti.Auth // zero value: BLUETTI SSO with the default client identity

tok, err := auth.LoginLocal(ctx, func(url string) error {
	fmt.Println("Open this URL to log in:", url)
	return nil
})
// Store tok (it marshals to JSON) and renew it before it expires:
tok, err = auth.Refresh(ctx, tok)
```

**From a web application.** Use your own redirect URL with `AuthCodeURL` and `Exchange`; see
`ExampleAuth_Exchange` in the package documentation.

`Refresh` returns an `*OAuthError` with `Code == "invalid_grant"` when the refresh token is no
longer valid; log in again in that case.

The token grants full access to the account. `gobluetti-login` creates token files with mode
`0600`; keep them out of version control and backups that others can read.

## Using the client

```go
c := gobluetti.NewClient(nil, tok)
c.OnToken = func(tok *gobluetti.Token) { /* persist it */ }

devs, err := c.Devices(ctx) // every station with its states (see the note on values below)
soc, _ := devs[0].State(gobluetti.FnSOC)
fmt.Println(devs[0].Model, soc.Value, soc.Unit)

err = c.Set(ctx, devs[0].SN, gobluetti.FnACOutput, "0") // AC output off

err = c.WatchUpdates(ctx, func(u gobluetti.Update) { // blocks; called for every push
	fmt.Println(u.SN, u.Values[gobluetti.FnSOC])
})
```

- A station is a list of states, exactly as the cloud describes it. Every state has a function
  code, a string value, and a type: `SENSOR`, `SWITCH` (`"1"`/`"0"`), or `SELECT`, which comes
  with its `Options`. The `Fn*` constants name the codes the official integration knows. Run
  `gobluetti device <sn>` to see what your station reports.
- The client renews the token by itself and calls `OnToken` with every new one. **Persist it**:
  BLUETTI rotates refresh tokens, so the old token stops working. When renewal is impossible,
  calls fail with `ErrLoginRequired`: log in again. That happens only when the token has no
  refresh token or when the sign-in server refuses the refresh. If the sign-in server is down,
  slow, or rate-limiting (a network error, HTTP 408, 429 or 5xx), the call fails with that error
  instead: try again later. `WatchUpdates` retries on its own.
- The cloud sometimes rejects even a token renewed seconds ago, and accepts the same token again
  within a minute. The call then fails with "the renewed token was rejected" and an `*APIError`
  with `MsgCode` 800, 801, 803 or 805, not with `ErrLoginRequired`: a new login does not help, so
  try again later. The client renews such a token again only 5 minutes after the last renewal.
- **Accounts held in Europe** may live on another data center, `https://gwde.bluettipower.com`.
  The default gateway answers such an account's token with `msgCode 805`, so every call fails
  with "the renewed token was rejected" (`MsgCode` 805) right after a fresh login, and keeps
  failing; logging in again does not help. The login
  response does not name the data center (reported for French and German accounts), so set
  `c.GatewayURL = "https://gwde.bluettipower.com"`; pushes then use that host too. A token
  `Host`, when SSO returns one, still wins. Do not use `gwpry.bluettipower.com`: it answers any
  account with code 0 and placeholder values (bluetti-community/bluetti-home-assistant#131). The
  `gobluetti` command uses the default gateway.
- **Bind each device once** with `c.Bind(ctx, sn)` (or `gobluetti bind <sn>`), as the official
  integration does during setup. Until then commands fail with `msgCode 403` ("device does not
  belong to the current user"), even though the device list shows the device.
- A `Client` is safe for concurrent use.
- API calls time out after 30 seconds unless you set `c.HTTPClient`. A command that timed out
  may still have reached the station: read its state before you send the command again.
- **A nil error from `Set` does not prove that the station did it.** It means only that the cloud
  accepted the command (`msgCode 0`). Owners of an Elite 200 V2 and an AC300 saw commands accepted
  this way and never applied (bluetti-community/bluetti-home-assistant#81). When it matters, read
  the state with `Device` or `DeviceStates` afterwards, but not at once: in one log there the
  cloud showed a change about 40 seconds after it happened.

### Live state from pushes

The cloud's REST API (`Devices`, `Device`, `DeviceStates`) can hang or time out for hours while
its websocket keeps pushing station readings about once a minute. `WatchUpdates` gives you those
readings without any REST call:

```go
last := map[string]map[string]string{} // sn → function code → value
err = c.WatchUpdates(ctx, func(u gobluetti.Update) {
	if last[u.SN] == nil {
		last[u.SN] = map[string]string{}
	}
	maps.Copy(last[u.SN], u.Values) // a push carries only some readings: merge, do not replace
})
```

- `u.Values` holds readings by function code: SOC, grid, AC, PV and DC power, the AC output
  switch, and the battery time left. `u.Fields` holds every reading under the cloud's own
  names, for example `batteryVoltage`. `u.Time` is when the station reported.
- A push can arrive up to about 20 seconds after its own `u.Time`, after `DeviceStates` already
  answered with a newer reading, and its `batterySoc` often trails the SOC `DeviceStates` reports.
  If you mix both sources, compare times before a push overwrites a value.
- Pushes can also come many hours late and out of order: one Elite 200 V2 got readings 12 to 28
  hours old for a while (bluetti-community/bluetti-home-assistant#81). The library passes every
  push on, so skip one whose `u.Time` is older than the last you used or too old for your purpose.
  `u.Time` is zero when the push carries no time.
- The callback runs on the goroutine that reads the websocket, one push at a time. **Return
  quickly**: hand the update to your own goroutine and do REST calls there. A callback that
  blocks delays every later push.
- `Watch(ctx, func(sn string))` still works and reports only which station changed.
- `WatchUpdates` reconnects by itself and never reports a lost connection as an error. Set
  `c.Logger` (a `*slog.Logger`) to see why each websocket session ended and when the next one
  starts. The same line says how long the STOMP `CONNECTED` took (`connect_wait`), the server's
  `heart_beat` header, how many frames and server heartbeats arrived (`frames`, `heartbeats`), and
  what came last (`last_frame`, `since_last_frame`). A session that gets no push for 10 minutes is dropped and subscribed again, even if
  the connection itself stays up. Pushes can stop for hours on the cloud's side. In one such
  outage the gateway took up to 2.5 minutes to answer the STOMP `CONNECT`, so `WatchUpdates`
  waits up to 5 minutes for it (the log says `no CONNECTED` when even that runs out). The gateway
  also closes a websocket on which the client has sent nothing for 60 seconds, so `WatchUpdates`
  sends a heartbeat every 10 seconds from `CONNECT` on. In that outage a
  fresh subscription still got no push while `DeviceStates` reported every power as `0`. There
  is nothing the client can do then but retry.
- `c.DeviceStates(ctx, sn1, sn2)` reads current values for several stations in one request. It
  is lighter than `Devices`, but has no names, options, or units. Since late November 2026 it
  has been reported to answer `msgCode` 0 with powers at `0` for running stations on several
  models while the BLUETTI app shows live values
  ([bluetti-home-assistant#221](https://github.com/bluetti-official/bluetti-home-assistant/issues/221)).
  A `0` W reading is not proof that the station is idle.
- **Read values from `DeviceStates` or pushes, not from `Devices`.** The device list may answer
  with `"0"` for every state of a running station, while `DeviceStates` and pushes carry real
  values. The official integration reads the list only during setup. Use `Devices`
  for names, options, and units. BLUETTI has said it will limit how often `DeviceStates` may be
  called: call it after a push, not on a short timer.

## Command line

```bash
go install github.com/Niord/gobluetti/cmd/gobluetti@latest
gobluetti devices                    # serial number, model, name, online/offline
gobluetti device <sn>                # every state: code, type, value, options
gobluetti set <sn> SetACECO 1        # one command; switches the real station
gobluetti watch                      # prints a line whenever a station changes; session log on stderr
gobluetti bind <sn> [<sn>]           # once per station, before the first set
```

It reads `~/.config/gobluetti/token.json` (`-token` to change it), the file that
`gobluetti-login -o` writes, and saves renewed tokens back to it.

## Safety

The library can switch the outputs of a real power station. Turning off AC or DC output cuts
power to everything plugged into it.

## License

[MIT](./LICENSE). Includes code ported from the BLUETTI Home Assistant integration, Copyright (c) 2025 Bluetti,
and from bluetti_mqtt, Copyright 2022 Stephen Augenstein. The package `modbus` embeds the register maps of
bluetti-registers and ports rules from bluetti-modbus, Copyright (c) 2026 Patrick762 and bluetti-community contributors.
