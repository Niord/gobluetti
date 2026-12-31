# Tasks

## 1. Maps

- [x] 1.1 Copy `ac200l.json` and `balco500.json` of bluetti-registers 0.0.85 into `modbus/maps/`;
  verify with `cmp` that all 12 files equal the release's and that the other ten did not change
  - All 12 files compare equal to tag 0.0.85; git shows only these two changed.
- [x] 1.2 Generate the comparison fixture from the bluetti-modbus `f219f00` profiles, replace
  `testdata/bluetti-modbus-e64f0e0.txt` with `testdata/bluetti-modbus-f219f00.txt`, and point
  `TestMatchesBluettiModbus` at it; verify its diff is one added and 15 removed fields and the
  test passes
  - The generator (not committed) parses the profiles without running them; on `e64f0e0` it reproduces the old fixture exactly. Diff: +1 `ac200l`, -15 `balco500`.
- [x] 1.3 Add `g_1_i_v` to `optionalFields` for `ac200l`, with tests in `conn_test.go` for a
  station that serves it and one that answers exception 2; verify both pass
  - The exception 2 case failed before the field was marked optional.
- [x] 1.4 Add tests that a full `balco500` read has `b_soc` and none of the 15 fields, and that
  reading `b_soc_total` fails without sending a frame; verify both pass
- [x] 1.5 Rewrite `plans.golden` with `-update`; verify the diff touches only `ac200l` and `balco500`
  - `balco500` goes from 12 to 17 requests: the removed fields leave gaps, and a request may not cover them.
- [x] 1.6 Update the release and commits named in `maps.go`, `doc.go`, `maps/README.md` and both
  READMEs, and say in both READMEs that a Balco 500's battery level is `b_soc`; verify
  `grep -rn "0\.0\.83\|e64f0e0" modbus README.md README_uk.md` finds nothing

## 2. Warning code

- [x] 2.1 Add a `TestDecode` case for bit 14 expecting `E127`, see it fail, then add bit 14 to
  `inverter_warning` in `maps.go`; verify it passes
  - Failed first with `bit 14`.

## 3. Checks

- [x] 3.1 Run `gofmt -l .` (empty), `go vet ./...`, `go build ./...`, `go test -race ./...` and
  `golangci-lint run ./...`; record the results here
  - gofmt empty, vet and build clean, golangci-lint 0 issues, `go test -race ./...` ok in all six packages (Go 1.27.4).
- [x] 3.2 Run `openspec validate modbus-maps-0-0-85 --strict`; record the result here
  - Valid.
- [x] 3.3 Review the diff, including for serial numbers and addresses; write the summary here
  - Two maps, one optional field, one warning bit, tests, fixture, version references and one README note. No serial numbers or addresses added. Not checked on a real AC200L or Balco 500.

## Workflow follow-up

- No check against a real station is planned.
- Archive the change after review.
