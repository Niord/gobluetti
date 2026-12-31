# Spec Delta

## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: Supported models
The library SHALL support the models of bluetti-registers release 0.0.85, by these ids and products:
`ac200l` (AC200L, AC200PL), `ac240` (AC240, AC240P), `ac300` (AC300), `ac500` (AC500), `balco260`
(Balco 260), `balco500` (Balco 500), `balcotrans` (Balco Transfer Hub), `ep2000` (EP2000),
`ep500p` (EP500Pro), `fp` (FridgePower), `pa030` (Apex 300), `smeter` (S Meter). It SHALL list
each id with its product names.

#### Scenario: Listing models
- **WHEN** the caller lists the supported models
- **THEN** the list has 12 entries, and the `ac200l` entry names AC200L and AC200PL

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
