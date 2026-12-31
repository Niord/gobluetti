# modbus-tcp Specification

## Purpose

Lets Go programs read BLUETTI stations over their local, unencrypted Modbus TCP server, without
the cloud: every field of the model's register map, or a chosen subset, and battery packs where
the model supports them. Read-only.

## Requirements

### Requirement: Supported models
The library SHALL support the models of bluetti-registers release 0.0.85, by these ids and products:
`ac200l` (AC200L, AC200PL), `ac240` (AC240, AC240P), `ac300` (AC300), `ac500` (AC500), `balco260`
(Balco 260), `balco500` (Balco 500), `balcotrans` (Balco Transfer Hub), `ep2000` (EP2000),
`ep500p` (EP500Pro), `fp` (FridgePower), `pa030` (Apex 300), `smeter` (S Meter). It SHALL list
each id with its product names.

#### Scenario: Listing models
- **WHEN** the caller lists the supported models
- **THEN** the list has 12 entries, and the `ac200l` entry names AC200L and AC200PL

### Requirement: Model check
Connecting with a model id that is not supported SHALL fail with an error wrapping
`ErrUnsupportedModel` before any connection is opened.

#### Scenario: Unknown model
- **WHEN** the caller connects with model `el300`
- **THEN** an error wrapping `ErrUnsupportedModel` is returned and no TCP connection is opened

### Requirement: Connection
Connecting SHALL take a host, or a host and port, and SHALL use port 502 when none is given. It
SHALL open one TCP connection and SHALL fail with an error when the caller's context ends first.
No encryption or login SHALL be performed.

#### Scenario: Default port
- **WHEN** the caller connects to `192.0.2.10` with model `pa030`
- **THEN** the library opens a TCP connection to `192.0.2.10:502`

#### Scenario: Port refused
- **WHEN** nothing listens on the station's Modbus TCP port
- **THEN** connecting returns an error

### Requirement: Request framing
Each request SHALL be one Modbus TCP frame: an MBAP header (a transaction identifier that changes
with every request, protocol identifier 0, the length of the rest, a unit identifier), function
`0x03` (read holding registers), the first register, and the register count, all big-endian.

#### Scenario: First request
- **WHEN** the first request on a connection reads 6 registers at register 50200 on unit 1
- **THEN** the library writes the bytes `00 01 00 00 00 06 01 03 C4 18 00 06`

### Requirement: Unit identifiers
Requests SHALL use unit identifier 1, except battery-pack reads, which SHALL use only the unit
identifiers that the "Battery packs" requirement assigns. The reason is that a request to any
other unit identifier stops Modbus TCP on some models (AC500) until the station is restarted.

#### Scenario: Reading a station
- **WHEN** the caller reads an `ac500`
- **THEN** every request carries unit identifier 1

### Requirement: Read only
The library SHALL send no function code other than `0x03`, and SHALL offer no way to send one.

#### Scenario: A full read writes nothing
- **WHEN** the caller reads any supported model
- **THEN** every frame written to the station has function code `0x03`

### Requirement: Response validation
A response SHALL be accepted only when its transaction identifier, protocol identifier, unit
identifier and function match the request and its byte count is twice the requested register
count. A function byte of `0x83` SHALL be returned as an error exposing the Modbus exception code.
Any other mismatch SHALL be returned as an error.

#### Scenario: Modbus exception
- **WHEN** the station answers a read with function `0x83` and exception code 2
- **THEN** the read returns an error exposing exception code 2

#### Scenario: Wrong transaction identifier
- **WHEN** the station answers request 3 with transaction identifier 2
- **THEN** the read returns an error

### Requirement: Request discipline
The library SHALL send one request at a time per connection, SHALL return an error when a response
does not complete within 5 seconds or before the caller's context ends, and SHALL NOT retry a
failed request.

#### Scenario: No response
- **WHEN** the station accepts a request and sends nothing back
- **THEN** the read returns a timeout error after 5 seconds and the request is not sent again

### Requirement: Failed connection
After a timeout, an I/O error, or an invalid response (any case except a Modbus exception), the
library SHALL close the connection, because the byte stream can no longer be trusted. Later reads
on it SHALL return an error without writing anything. A Modbus exception SHALL leave the
connection usable.

#### Scenario: Read after a timeout
- **WHEN** a read timed out and the caller reads again on the same connection
- **THEN** an error is returned and no frame is written

### Requirement: Isolated reads
For `ac200l`, `ac240`, `ac300`, `ac500`, `balcotrans`, `ep500p` and `pa030`, every field SHALL be
read with a request of its own, covering exactly that field's registers. The reason is that on
these models a block read across fields has timed out, or (Balco Transfer Hub) returned shifted
data without an error.

#### Scenario: Adjacent fields on the Transfer Hub
- **WHEN** a `balcotrans` is read and its map has fields at 50210–50211 and 50212–50213
- **THEN** they are read with two requests, one per field

### Requirement: Joined reads
For `balco260`, `balco500`, `ep2000`, `fp` and `smeter`, fields whose registers are contiguous MAY
be joined into one request, up to 20 registers on `balco260` and `fp` and 50 on the others. A
request SHALL NOT include any register that belongs to no field, because these models give no reply
to a request that touches an address they do not serve.

#### Scenario: Gap between fields
- **WHEN** an `ep2000` map has a field ending at 50275, no field at 50276–50287, and a field starting at 50288
- **THEN** no request covers both 50275 and 50288

#### Scenario: Span limit
- **WHEN** a `balco260` map has fields covering 50001–50031 without a gap
- **THEN** no request reads more than 20 registers

### Requirement: Optional fields
A field that the library marks optional for a model, because some firmware does not serve it
(for `balco260`, the working mode at 57020; for `ac200l`, the grid voltage at 50236), SHALL be
read in a request of its own. When that request returns Modbus exception 2, the field SHALL be
left out of the result and the read SHALL continue.

#### Scenario: Firmware without the working mode
- **WHEN** a `balco260` answers the 57020 read with exception 2
- **THEN** the result has every other field and no working mode, and no error is returned

#### Scenario: AC200L with the grid voltage
- **WHEN** an `ac200l` serves 50236 = 231
- **THEN** the result has reading `g_1_i_v` with value 231 and unit `V`

#### Scenario: AC200L without the grid voltage
- **WHEN** an `ac200l` answers the 50236 read with exception 2
- **THEN** the result has every other field and no `g_1_i_v`, and no error is returned

### Requirement: Selected fields
The caller SHALL be able to read a chosen subset of the model's fields by name. Only the requests
those fields need SHALL be sent. A name the model's map does not have SHALL fail the read with an
error naming it, before any request is sent.

#### Scenario: Powers only
- **WHEN** the caller reads only `ac_o_p_total` and `b_soc_total` of a `pa030`
- **THEN** two requests are sent and two readings are returned

#### Scenario: Unknown field name
- **WHEN** the caller asks a `pa030` for field `b_soc_avg`
- **THEN** an error naming `b_soc_avg` is returned and nothing is sent

### Requirement: Number decoding
Numeric fields SHALL be decoded by content type from big-endian 16-bit registers, with 32- and
64-bit values least significant word first: `int` and `int16` signed; `uint`, `uint16`, `uint32`
and `serial` unsigned; `float32` IEEE 754; `bool` as 0 or 1. A field's width SHALL be its map
`length`, or the content type's own width. The value SHALL then be multiplied by the field's scale,
and the field's offset SHALL be added.

#### Scenario: Apex 300 numbers
- **WHEN** a `pa030` serves 50002 = 527, 50006 = `0xFF9C`, and 50012–50013 = `0x15C4 0x0000`
- **THEN** the AC output power is 527 W, the grid input power −100 W, and the AC output energy 557.2 kWh

#### Scenario: Temperature offset
- **WHEN** an `ep2000` serves 51224 = 62 and the field has offset −40
- **THEN** the pack average temperature is 22 °C

### Requirement: Text decoding
Text fields SHALL be decoded by content type: `string` as two ASCII characters per register, low
byte first, and `string_swapped` high byte first, both with every NUL byte dropped; `version`
as `major.minor.patch` and `version2` as `major.minor` from a 32-bit value (major×10000 +
minor×100 + patch, and major×100 + minor).

#### Scenario: Apex 300 texts
- **WHEN** a `pa030` serves 50200–50205 = `0x5041 0x3033 0x0030 0 0 0` and 50210–50211 = `0x5D01 0x0003`
- **THEN** the device type is `PA030` and the ARM version is `2204.17`

### Requirement: Enum decoding
An `enum` field SHALL carry its code and the option name for that code. For the fault and warning
fields (options `inverter_fault`, `inverter_warning`), every set bit SHALL be its own code, and the
reading SHALL carry the names of all set bits. A code without a name SHALL be kept, without an error.

#### Scenario: Two warnings
- **WHEN** a warning field has bits 0 and 7 of its first register set
- **THEN** the reading names the two warnings for those bits

#### Scenario: Grid not connected
- **WHEN** a warning field has only bit 14 of its first register set
- **THEN** the reading's text is `E127`

#### Scenario: Enum code without a name
- **WHEN** an enum field holds a code its option list does not name
- **THEN** the reading carries the code and no option name, and no error is returned

### Requirement: Decoding corrections
Where real units contradict the map, the library SHALL decode as the units do: `b_i_e` and `b_o_e`
as 32-bit unsigned; `pv_dc_count` as bits 0–3 and `pv_ac_count` as bits 4–7 of register 50267;
`smeter` `d_status` as bit 2; and `b_c` on `balco260` and `fp` as |raw − 30000| × 0.1 A, with raw 0
giving no reading.

#### Scenario: Balco pack current
- **WHEN** a `balco260` serves 51220 = 30123
- **THEN** the pack current is 12.3 A

### Requirement: Readings
A read SHALL return one reading per field that was read: the field name as in bluetti-registers,
its first register, its value, its unit when the map gives one, and its text where the content
type has one, in address order.

#### Scenario: Field names
- **WHEN** a `pa030` is read
- **THEN** the AC output power is returned as reading `ac_o_p_total` with unit `W`

### Requirement: Battery packs
Reading battery pack `n` SHALL be supported only for these models and unit identifiers:
`balco260` and `balco500`, packs 2 to 6 at unit 41 + (n − 2), with pack 1 being the station's
own fields; `fp`, packs 1 to 6 at unit 41 + (n − 1). Only the model's pack fields (51200–51249)
SHALL be read. For any other model or pack number, the read SHALL fail with an error wrapping
`ErrNotSupported` and SHALL send nothing.

#### Scenario: Second Balco pack
- **WHEN** the caller reads pack 2 of a `balco260`
- **THEN** the requests go to unit 41 and cover only registers 51200–51249 of the map

#### Scenario: Model without pack unit ids
- **WHEN** the caller reads pack 2 of a `pa030` or an `ac500`
- **THEN** an error wrapping `ErrNotSupported` is returned and no frame is written

### Requirement: Absent pack
A pack read whose type string is empty and whose voltage is 0 SHALL return an error wrapping
`ErrNoPack` instead of readings, because a slot with no reporting pack answers with zeros.

#### Scenario: Sleeping pack
- **WHEN** unit 42 answers the pack block with an empty type and 0 V
- **THEN** reading that pack returns an error wrapping `ErrNoPack`

### Requirement: S Meter connections
For model `smeter`, each read SHALL use a new TCP connection to the same address and close it
afterwards, because some S Meter firmware serves its measurements only on the first read of a
connection.

#### Scenario: Two reads
- **WHEN** the caller reads an `smeter` twice
- **THEN** two TCP connections are opened, one per read, and each is closed after its read

### Requirement: Closing
Closing a connection SHALL close its TCP connection. Reads on a closed connection SHALL return an
error without writing anything.

#### Scenario: Read after close
- **WHEN** the caller reads after closing the connection
- **THEN** an error is returned and no frame is written

### Requirement: Balco 500 fields not offered
For `balco500` the library SHALL NOT offer the fields that a real station was found not to serve
or to serve with a wrong value: `g_i_p_local`, `ac_o_p_local`, `g_i_e_local`, `ac_o_e_local`,
`d_self_consumption`, `g_1_i_c`, `ac_1_o_c`, `d_num_battery_packs`, `b_soc_total`, `b_soh_total`,
`b_status`, `b_time_to_full_total`, `b_time_to_empty_total`, `b_time_to_full` and
`b_time_to_empty`.

#### Scenario: Full read of a Balco 500
- **WHEN** the caller reads every field of a `balco500`
- **THEN** the result has `b_soc`, `b_v_total` and `b_c_total`, and none of the 15 fields

#### Scenario: Asking for a field that is not offered
- **WHEN** the caller reads `b_soc_total` of a `balco500`
- **THEN** an error naming `b_soc_total` is returned and nothing is sent
