# Tasks

## 1. State readings (ble-legacy: Station state, Firmware versions, Generation and battery voltage, AC path and DC input readings, Screen sleep reading)

- [x] 1.1 In `ble/conn.go`, add type `ACMode` with its constants and `String`, and type `ScreenSleep` with `ScreenSleep30s`, `ScreenSleep1m`, `ScreenSleep5m`, `ScreenSleepNever` and `String` (design 2, 3); verify a table test covers every named value and an unknown value falling back to its number
- [x] 1.2 Add the new `State` fields (design 3) and make `State` read 10–49, 70–92, and 3061 (design 1), decoding per the specs; verify `TestStateDecoding` with the spec scenarios' register values (including ARM `4008.05` from 7589/6) and the three expected read frames, and update `TestConcurrentRequests` to 12 frames
- [x] 1.3 Add a test that a Modbus exception on the 70–92 read makes `State` return an error exposing the code (scenario "Detail read fails")

## 2. Writes (ble-legacy: Power off, Screen sleep setting, Output switches)

- [x] 2.1 Add `Conn.PowerOff` (write 1 to 3060) and `Conn.SetScreenSleep` (2–5 to 3061, other values rejected before any write) with doc comments that say what is switched and that 3061 is the screen; verify frames `01 06 0B F4 00 01`+CRC and `01 06 0B F5 00 02`+CRC in `TestOutputs`, and that `SetScreenSleep(0)` writes no frame
- [x] 2.2 Add a test that a power-off write with no answer returns the timeout error after 5 s and writes the frame once (scenario "Station silent after power off", under `testing/synctest`)
- [x] 2.3 Update the package doc in `ble/doc.go` to name `PowerOff` and `SetScreenSleep` next to the output switches; verify `go doc ./ble` shows it

## 3. CLI (ble-cli: Commands, Output, One command per run)

- [x] 3.1 In `ble/cmd/gobluetti-ble/main.go`, parse `set <name> power off` and `set <name> screen 30s|1m|5m|never`, update the usage string and the command doc; verify `TestParse` cases for both and `TestRunUsage` rejects `set AC200M1 power on` and `set AC200M1 screen 2m`
- [x] 3.2 Print the new state lines with units and the confirmation lines for power off and screen sleep; verify `TestFormatState` and a test for the two confirmation lines

## 4. Documentation

- [x] 4.1 README.md and README_uk.md, section on BLE: new readings, controls (screen sleep, power off with its warning), CLI examples; keep "Checked on an AC200MAX" limited to what task 6 actually checked; verify both files have the same facts
- [x] 4.2 Edit the Purpose of `openspec/specs/ble-cli/spec.md` and `openspec/specs/ble-legacy/spec.md` to mention power off and screen sleep next to the output switches; verify `openspec validate --strict ble-detail-and-power` passes

## 5. Gate

- [x] 5.1 In `ble/`: `gofmt -l .` empty, `go vet ./...`, `go test -race ./...`, `go build ./...`, `golangci-lint run ./...`; and the same gate in the root module to confirm it is untouched; record the output summary here
  - 2026-12-04, `ble/`: gofmt empty, vet and build clean, `go test -race -count=1 ./...` ok in `ble` and `ble/cmd/gobluetti-ble`, golangci-lint 0 issues, `go fix -diff` empty. New tests pass under `-v`: TestStateDecoding, TestStateDetailException, TestEnumStrings, TestOutputs (power off, screen 30s), TestScreenSleepRejected, TestPowerOffNoResponse, TestConcurrentRequests, TestParse, TestRunUsage, TestFormatState, TestFormatSet.
  - Root module: gofmt empty, vet, build, `go test -race` ok in all 6 packages, golangci-lint 0 issues; no root file changed.
  - Expected frames and CRCs were computed by a separate script, not by the code under test.
- [x] 5.2 Secrets check: grep the diff for serials, tokens, emails; only the made-up serial `2235000000001` and `AC200M1` may appear
  - grep for 10+ digit numbers and email-like strings over the diff and the change directory: no match besides this task's own text.

## 6. Real station (only with the owner present, each command confirmed separately)

- [x] 6.1 Read-only: `gobluetti-ble state` on the AC200MAX; record whether the 70–92 and 3061 reads succeed and whether values match the station display (no serial numbers). If a read fails, fall back to upstream's read split and update the spec and design through this change before continuing
  - 2026-12-04, AC200MAX, run by the owner, reported by the owner (output not seen by the implementer): `state` succeeded, so the station serves 70–92 and the single register 3061 in one request each; the readings were consistent with the station display. No fallback needed.
- [x] 6.2 `set <name> screen …`, only after the owner confirms that command: record the echo and that the screen behaves as set; restore the previous value with another confirmed command
  - 2026-12-04, AC200MAX, run by the owner: worked as expected (echo accepted, screen behaved as set), per the owner's report.
- [x] 6.3 `set <name> power off`, only after the owner confirms that command and that nothing critical is plugged in: record whether the echo arrives or the call times out, and update the `PowerOff` doc comment to state what callers see
  - 2026-12-04, AC200MAX, run by the owner: the station powered off as commanded. Whether the command printed the confirmation (echo arrived) or the 5 s timeout error was not observed, so the `PowerOff` doc comment still describes both outcomes. Closed as is by the owner's decision: the library behaves correctly either way.

## 7. Review and pull request

- [x] 7.1 Write the final review summary here: spec coverage, deviations from upstream and from pull request #1, what was and was not checked on a real station
  - Implemented: `State` fields for firmware, generation, battery voltage, AC path, DC input sensors, and screen sleep; types `ACMode` and `ScreenSleep`; `Conn.PowerOff` and `Conn.SetScreenSleep`; CLI `set … power off` and `set … screen …`, new state lines, `formatSet`; READMEs (en/uk), `ble/doc.go`, Purpose of both BLE specs.
  - Spec coverage: every new or modified ble-legacy scenario has a test in `conn_test.go` (state decoding and frames, detail-read exception, enum names and unknown values, power-off and screen-sleep frames, rejected screen values, power-off timeout without retry); ble-cli scenarios in `main_test.go` (parse, usage for `power on` and `screen 2m`, state and set output). The "Power off without an answer" CLI scenario relies on `run` returning the library's timeout error unchanged, which `TestPowerOffNoResponse` covers at the library level.
  - Deviations from upstream: reads 70–92 and the single register 3061 instead of upstream's 70/21 and 3001/61 blocks (confirmed on an AC200MAX in 6.1); power off is write-only, not a readable switch.
  - Deviations from pull request #1: archived change left untouched (new change instead); register 3061 named as the screen's sleep (`ScreenSleep`, CLI `screen`); three reads instead of four; unit suffix on `BatteryVoltageV`; spec firmware example uses a realistic `4008.05`; no claim about generation reading 0.
  - Real station: state, screen sleep, and power off checked on an AC200MAX by the owner (6.1–6.3); what `power off` prints (echo or timeout) was not observed.
- [x] 7.2 Commit with a `Co-authored-by` trailer for the pull request #1 author (from its commit), after the user approves the commit
- [x] 7.3 Draft the English comment for pull request #1 (thanks, what was reused, why not merged as is: archived change edited, 3061 is the screen, unverified power off, read pattern) and post it and close the pull request only after the user approves the text
  - 2026-12-04: the owner posted the comment and closed pull request #1.

## Workflow follow-up

- Archive the change with `openspec-archive-change` once tasks 1–7 are done.
- Tag `ble/v0.2.0` only when the user asks for a release.
