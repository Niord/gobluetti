# Tasks

## 1. Package, maps, licence

- [x] 1.1 Create `modbus/doc.go` with the package comment (read-only, supported models, enable Modbus TCP on the station with Crypt Enable off, one `Conn` per station polled at about 15 s, subset reads for frequent polling, no reconnect loops); verify `go build ./...` passes and `git diff go.mod go.sum` is empty
- [x] 1.2 Copy the 12 `modbus-tcp/*.json` maps of bluetti-registers release `0.0.83` into `modbus/maps/` unchanged, with a README naming the release and the MIT notice; verify the copies are byte-identical to the tag
- [x] 1.3 Add the bluetti-community MIT notice (Copyright (c) 2026 Patrick762) to `LICENSE`; verify the upstream BLUETTI and bluetti_mqtt notices are still there

## 2. Framing and validation (modbus-tcp: Request framing, Unit identifiers, Read only, Response validation)

- [x] 2.1 Write the contract tests first: the `00 01 00 00 00 06 01 03 C4 18 00 06` frame, a `0x83` exception exposing code 2 as `*ExceptionError`, a wrong transaction id, a wrong unit or protocol id, and a byte count that does not match; verify they fail before the code exists
- [x] 2.2 Implement the request builder (counter transaction id from 1, function `0x03` only, unit id passed by the caller) and the response reader and validator; verify the 2.1 tests pass

## 3. Connection (modbus-tcp: Model check, Connection, Request discipline, Failed connection, Closing, S Meter connections)

- [x] 3.1 Implement `Dial` (model check with `ErrUnsupportedModel` before dialing, default port 502, context-bounded) and `Conn` with a request mutex, a 5 s per-request deadline bounded by the context, and no retries; verify tests for an unknown model (no dial), the default port, a refused connection, and cancellation during dial
- [x] 3.2 Close and mark the `Conn` failed on timeout, I/O error, or invalid response, but not on a Modbus exception; implement `Close`; verify with `testing/synctest` over `net.Pipe`: a timeout after 5 s with no second write, read-after-timeout and read-after-close write nothing, and read-after-exception sends the next request
- [x] 3.3 Implement the `smeter` fresh connection per read; verify with the fake server that two reads open and close two connections
- [x] 3.4 Verify `go test -race ./modbus` passes with concurrent `Read` calls on one `Conn`

## 4. Maps, planning, decoding (modbus-tcp: Supported models, Isolated reads, Joined reads, Optional fields, Selected fields, Number decoding, Text decoding, Enum decoding, Decoding corrections, Readings)

- [x] 4.1 Load the embedded maps once; add the option lists of every enum the maps use from bluetti-modbus `e64f0e0` `enums/`; implement `Models()` with product names; verify a test that all 12 maps load, every field has a known content type and every `options` value resolves, and `Models()` lists the 12 ids with their products
- [x] 4.2 Implement the correction tables of design decision 2 (isolated models, spans, `b_i_e`/`b_o_e` width, nibbles, `d_status` bit, `b_c` reference, optional 57020), each entry commented with its bluetti-modbus source; verify a test that compares, for every field of every model, our width and decoder kind with a table taken from bluetti-modbus `e64f0e0`, the EP2000 32-bit fields being the only, documented, difference
- [x] 4.3 Implement the request planner (isolated: one request per field; joined: contiguous fields within the model's span, never across a register outside a field; optional fields alone) and subset planning; verify a table test over all 12 maps for these rules, the Transfer Hub, EP2000 gap and Balco span scenarios, and a golden file of every model's plan
- [x] 4.4 Implement decoding for every content type, scale, offset, enums with names, bit-set fault and warning fields, and the corrections; verify table tests for the spec scenarios (527 W, −100 W, 557.2 kWh, 22 °C, `PA030`, `2204.17`, two warnings, an unknown enum code, 12.3 A Balco pack current, raw 0 giving no reading) and one case per content type
- [x] 4.5 Implement `Read(ctx, fields...)` with the fake server serving a register image per model (probe values for `pa030`); verify tests for the full `pa030` read in address order, a two-field subset sending two requests, an unknown field name sending nothing, a `balco260` without 57020 (exception 2, other fields returned), and that every frame uses function 03 and unit 1
- [x] 4.6 Write doc comments for every exported identifier (`Model`, `Reading` fields, units, serials in `Text`, read-only, pacing, one client per station); verify `go doc -all ./modbus` reads correctly and golangci-lint is clean

## 5. Battery packs (modbus-tcp: Battery packs, Absent pack)

- [x] 5.1 Implement `Pack` (balco260/balco500 n 2–6 → unit 41 + n − 2, fp n 1–6 → unit 41 + n − 1, only fields 51200–51249, `ErrNotSupported` otherwise with no frame sent, `ErrNoPack` for an empty type and 0 V); verify tests for Balco pack 2 at unit 41, FP pack 1 at unit 41, `pa030` and `ac500` refused with no write, pack 1 and pack 7 of a Balco refused, and a sleeping pack

## 6. CLI `gobluetti-modbus` (modbus-cli)

- [x] 6.1 Implement `cmd/gobluetti-modbus` (`models` with products; `[-timeout d] [-pack n] [-fields a,b] <model> <host>`; `run(ctx, args, stdout, stderr)`; usage errors before any connection; `name: value unit` lines with text, without serials; the refused-connection hint); verify tests against the fake server for `models`, the `pa030` output (`ac_o_p_total: 527 W`, no serial), `-fields`, an unknown model, a missing host, `-pack 0`, a refused port, and an unreachable host with a short timeout
- [x] 6.2 Write the command doc comment (usage, enabling Modbus TCP, read-only, serials hidden); verify `go doc ./cmd/gobluetti-modbus`

## 7. Docs and real-device check

- [x] 7.1 Add a "Local Modbus TCP" section to `README.md` and `README_uk.md` together (models with product ids and the firmware that brought Modbus TCP, enabling it with Crypt Enable off and VPP on the EP2000, LAN exposure and the station password, install, pacing and subset reads, known map differences, and the Apex 300 pack count and time fields), and update the `openspec/config.yaml` context and the CLAUDE.md scope constraint; verify both READMEs have the same sections and facts and `openspec validate modbus-tcp-read --strict` passes
- [x] 7.2 Real device, read-only, with the owner's go-ahead: `gobluetti-modbus pa030 <host>` once on the Apex 300, compared with the app (AC output, PV and grid input, battery %, output switches, firmware versions); record the outcome here with no serial number or address
  - 2026-12-04, with the owner's go-ahead: one full read of an Apex 300 (IoT 8026.17) on grid, charging, exit 0, about 70 requests, the station stayed responsive. Readings consistent with each other: grid in 2179 W (229 V, 9.5 A, 50 Hz, input limit 10 A), AC out 675 W (230.4 V, 7 A), battery 53.81 V × 24.7 A charging, 69 %, SOH 96 %, 192 min to full, PV 0 W on two DC inputs; AC output on, DC output off, grid input on; ARM 2204.17, DSP 2174.18, IoT 8026.17 (same as the earlier probe); work mode backup, charging mode turbo, SOC limits 20–80 %. `d_num_battery_packs` reads 0 with four expansion packs attached, as in the probe. The owner compared it with the BLUETTI app: grid input, AC output, battery %, charging state, output switches and charging mode match

## 8. Integration checks

- [x] 8.1 Run the full gate in the root module and in `ble/` (`gofmt -l .`, `go mod tidy -diff`, `go vet ./...`, `go test -race ./...`, `go build ./...`, `golangci-lint run ./...`, govulncheck); record the output here
  - 2026-12-03, go1.27.4 darwin/arm64 (module directive go 1.26.0), golangci-lint with the repository `.golangci.yml`.
  - Root module: gofmt empty, `go mod tidy -diff` clean, vet ok, build ok, `test -race` ok in all 6 packages (`modbus`: 57 tests, `cmd/gobluetti-modbus`: 5), lint `0 issues`; govulncheck: 0 vulnerabilities affecting the code (2 in required modules, not called; already there before this change).
  - `ble` module: gofmt empty, tidy clean, vet/build ok, `test -race` ok, lint `0 issues`; govulncheck: 0 affecting the code (1 in a required module, not called).
  - `go.mod`/`go.sum` unchanged: no new dependency.
- [x] 8.2 Check the diff, maps, and fixtures for secrets, real serial numbers, and the station's IP address; record the result here
  - grep over the 35 new and changed files: the station's IP does not appear; the only LAN addresses are the README examples 192.168.1.50/.60 and the station access point 192.168.8.1; no emails, tokens, or digit runs of 10 or more outside the copied maps.
  - The Apex 300 probe fixture (`probePA030`) leaves the serial registers out; the CLI test uses a made-up serial (0x1234 0x5678) and asserts it is not printed.
- [x] 8.3 Write the final review summary here
  - Scope delivered: package `modbus` (read-only Modbus TCP, function 03, unit 1 plus the confirmed Balco/FridgePower pack ids), the 12 bluetti-registers 0.0.83 maps embedded unchanged with the bluetti-modbus e64f0e0 corrections in code, and the `gobluetti-modbus` CLI. No new dependency; the cloud API is untouched.
  - Every requirement of the `modbus-tcp` and `modbus-cli` deltas has a test against a fake station; the plan per model is pinned by `testdata/plans.golden`, and every field's width and decoder kind is checked against bluetti-modbus (the EP2000 32-bit fields are the one documented difference).
  - Deviations found during apply and folded into the artifacts: `ExceptionError` instead of `ModbusError` (stutter); option names taken from bluetti-modbus, not `enums.json` (wrong `ups_working_mode` codes); every NUL dropped from strings (`PA030` holds one inside); `-fields` with `-pack` rejected.
  - Real device: one read-only probe series and one CLI read on an Apex 300, matching the app. The other 11 models are checked only against the community maps and their confirmed rules, not on hardware.
  - Known gaps, documented in the READMEs: the Apex 300 reports 0 expansion packs at 51001 and the same time in 51007/51008; pack ids 41+ are not read on models other than Balco 260/500 and FridgePower. Writes and the other follow-ups stay in design.md decision 10.

## Workflow follow-up

- Archive the change with `openspec-archive-change` after 8.3.
- Later changes, listed in design.md decision 10: writes; the station web page's WebSocket API (Modbus enabled/encrypted, cloud link, firmware); mDNS discovery; more legacy BLE models from the bluetti-registers BLE maps; the cloud findings (`ha/v2/devices`, more gateways, `getDeviceLastAlive`).
