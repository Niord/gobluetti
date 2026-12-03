# modbus-cli Specification

## Purpose

Gives people a command-line tool, `gobluetti-modbus`, to list the supported models and read a
BLUETTI station once over its local Modbus TCP server, without the cloud.

## Requirements

### Requirement: Commands
The tool SHALL accept `models`, or `[-timeout d] [-pack n] [-fields a,b,...] <model> <host>`,
where `<host>` is a host or `host:port`. A missing or extra argument, an unknown model, a
`-pack` value below 1, or `-fields` together with `-pack` SHALL print the usage to stderr and exit
with a non-zero status without opening a connection.

#### Scenario: Unknown model
- **WHEN** the user runs `gobluetti-modbus el300 192.0.2.10`
- **THEN** the usage is printed to stderr, the exit status is non-zero, and no connection is opened

### Requirement: Model list
`models` SHALL print one line per supported model: its id and its product names, and exit with 0.

#### Scenario: Listing models
- **WHEN** the user runs `gobluetti-modbus models`
- **THEN** one of the 12 lines names `pa030` and Apex 300, and the exit status is 0

### Requirement: Time limit
A read SHALL stop after the `-timeout` duration, 30 seconds by default, and on Ctrl-C, and SHALL
then exit with a non-zero status.

#### Scenario: Station does not answer
- **WHEN** the user runs `gobluetti-modbus -timeout 5s pa030 192.0.2.10` and the station never answers
- **THEN** the tool prints an error to stderr within about 5 seconds and exits with a non-zero status

### Requirement: Refused connection hint
When the connection is refused, the error SHALL say that Modbus TCP may be off and that it is
turned on in the station's web page (Crypt Enable off).

#### Scenario: Modbus TCP off
- **WHEN** nothing listens on port 502 of the given host
- **THEN** stderr says the connection was refused and points to the station's web page setting

### Requirement: Output
On success the tool SHALL print one `name: value unit` line per reading in address order, with the
text where the reading has one, and exit with 0. Serial numbers SHALL NOT be printed, so the output
can be shared in bug reports. Errors SHALL be printed to stderr, with a non-zero exit status.

#### Scenario: Reading printed
- **WHEN** a `pa030` reports 527 W AC output
- **THEN** stdout has the line `ac_o_p_total: 527 W`, no serial number, and the exit status is 0

#### Scenario: Selected fields
- **WHEN** the user runs `gobluetti-modbus -fields ac_o_p_total,b_soc_total pa030 192.0.2.10`
- **THEN** stdout has exactly those two lines

### Requirement: One read per run
The tool SHALL open one connection, make one read (the station, or pack `n` with `-pack`), and
close the connection before it exits.

#### Scenario: Pack read
- **WHEN** the user runs `gobluetti-modbus -pack 2 balco260 192.0.2.10`
- **THEN** only pack 2 is read, and the tool prints its readings
