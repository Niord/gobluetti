# Spec Delta

## MODIFIED Requirements

### Requirement: Station state
Reading the state SHALL read registers 10–49, 70–92, and 3061, and SHALL decode:
device type (registers 10–15, ASCII, trailing NULs dropped), serial number (registers 17–20,
low word first), DC input power W (36), AC input power W (37), AC output power W (38), DC output
power W (39), battery percent (43), AC output on (48 = 1), DC output on (49 = 1), pack slot count
(91), and the readings below. Registers are unsigned 16-bit big-endian. A failed read SHALL fail
the whole state.

#### Scenario: Decoding a state
- **WHEN** register 37 is `0x01F4`, register 43 is `0x0055`, register 48 is `1`, and register 49 is `0`
- **THEN** the state has AC input 500 W, battery 85 %, AC output on, and DC output off

#### Scenario: Pack slots are not connected packs
- **WHEN** an AC200MAX with only its internal pack reports register 91 as `3`
- **THEN** the state has 3 pack slots, and packs 2 and 3 read as empty slots

#### Scenario: State read frames
- **WHEN** the caller reads the state
- **THEN** the library sends exactly three read requests, for registers 10–49, 70–92, and 3061, and writes nothing

#### Scenario: Detail read fails
- **WHEN** the station answers the read of registers 70–92 with a Modbus exception
- **THEN** reading the state returns an error exposing the exception code

### Requirement: Output switches
Switching the AC output SHALL write register 3007, and switching the DC output SHALL write
register 3008: value `1` for on and `0` for off, as exactly one write request. The write SHALL
succeed only when the response echoes the register and value. The library SHALL NOT write any
register other than 3006, 3007, 3008, 3060, and 3061.

#### Scenario: AC output off
- **WHEN** the caller switches the AC output off
- **THEN** the library writes `01 06 0B BF 00 00` followed by its CRC, once

#### Scenario: Echo mismatch
- **WHEN** the station answers a DC-on write with an echo of value `0`
- **THEN** the call returns an error

## ADDED Requirements

### Requirement: Firmware versions
The state SHALL report the ARM firmware version from registers 23–24 and the DSP firmware version
from registers 25–26. Each is a 32-bit value with the first register as the low 16 bits, divided
by 100 and shown as text with two decimal places.

#### Scenario: ARM firmware
- **WHEN** register 23 is `7589` and register 24 is `6`
- **THEN** the state reports ARM firmware `4008.05`

### Requirement: Generation and battery voltage
The state SHALL report total generation in kWh from register 41 (value / 10) and the total
battery voltage in V from register 92 (value / 100).

#### Scenario: Generation and voltage
- **WHEN** register 41 is `100` and register 92 is `5324`
- **THEN** the state reports 10.0 kWh generated and a battery voltage of 53.24 V

### Requirement: AC path and DC input readings
The state SHALL report the AC output mode (register 70: `0` stop, `1` inverter, `2` bypass C,
`3` bypass D, `4` load matching; any other value is reported as its number), AC voltage V (71),
AC current A (72, value / 10), inverter power W (73), AC frequency Hz (74, value / 10), DC input
voltage V (86), measured DC input power W (87, value / 10), and DC input current A (88, value /
100).

#### Scenario: Inverter running
- **WHEN** registers 70–74 are `1`, `230`, `20`, `300`, `500` and registers 86–88 are `48`, `1200`, `250`
- **THEN** the state reports AC mode inverter, 230 V, 2.0 A, 300 W, 50.0 Hz, and DC input 48 V, 120.0 W, 2.50 A

#### Scenario: Unknown AC mode
- **WHEN** register 70 is `9`
- **THEN** the state reports AC mode `9`

### Requirement: Screen sleep reading
The state SHALL report the screen auto-sleep setting from register 3061: `2` is 30 seconds, `3`
is 1 minute, `4` is 5 minutes, `5` is never. Any other value SHALL be reported as its number.
The setting controls when the station's screen turns off, not the station.

#### Scenario: Screen never sleeps
- **WHEN** register 3061 is `5`
- **THEN** the state reports screen sleep `never`

### Requirement: Power off
Powering the station off SHALL write `1` to register 3060 as exactly one write request, and
SHALL succeed only when the response echoes the register and value. When no response arrives
within the request timeout, the call SHALL return the timeout error without retrying; that error
does not tell whether the station turned off.

#### Scenario: Power off frame
- **WHEN** the caller powers the station off
- **THEN** the library writes `01 06 0B F4 00 01` followed by its CRC, once

#### Scenario: Station silent after power off
- **WHEN** the station does not answer the power-off write within 5 seconds
- **THEN** the call returns a timeout error and the frame is not written again

### Requirement: Screen sleep setting
Setting the screen auto-sleep SHALL write `2` (30 seconds), `3` (1 minute), `4` (5 minutes), or
`5` (never) to register 3061 as exactly one write request, and SHALL succeed only when the
response echoes the register and value. Any other value SHALL be rejected without sending
anything.

#### Scenario: Screen sleep 30 seconds
- **WHEN** the caller sets screen sleep to 30 seconds
- **THEN** the library writes `01 06 0B F5 00 02` followed by its CRC, once

#### Scenario: Invalid screen sleep
- **WHEN** the caller sets screen sleep to the value `0`
- **THEN** an error is returned and no frame is written
