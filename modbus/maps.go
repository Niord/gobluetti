package modbus

import (
	"cmp"
	"embed"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// The register maps of bluetti-registers release 0.0.85, unchanged; see
// maps/README.md.
//
//go:embed maps/*.json
var mapFiles embed.FS

// A Model is a supported station model.
type Model struct {
	ID       string   // the id Dial takes, as named by bluetti-registers, e.g. "pa030"
	Products []string // the products the id covers, e.g. "Apex 300"
}

// products names the products each map covers; two maps serve two products
// each (bluetti-modbus README: an AC200PL reads as the AC200L, an AC240P as
// the AC240).
var products = map[string][]string{
	"ac200l":     {"AC200L", "AC200PL"},
	"ac240":      {"AC240", "AC240P"},
	"ac300":      {"AC300"},
	"ac500":      {"AC500"},
	"balco260":   {"Balco 260"},
	"balco500":   {"Balco 500"},
	"balcotrans": {"Balco Transfer Hub"},
	"ep2000":     {"EP2000"},
	"ep500p":     {"EP500Pro"},
	"fp":         {"FridgePower"},
	"pa030":      {"Apex 300"},
	"smeter":     {"S Meter"},
}

// Models returns the supported models, sorted by id.
func Models() []Model {
	ids := make([]string, 0, len(products))
	for id := range products {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	ms := make([]Model, len(ids))
	for i, id := range ids {
		ms[i] = Model{ID: id, Products: slices.Clone(products[id])}
	}
	return ms
}

// Corrections to the maps, ported from bluetti-modbus f219f00 (import.py
// unless noted). Each is behavior an owner found on a real unit.
var (
	// isolatedModels are read one field per request: a block read across
	// fields timed out on the AC500, AC200L and EP500Pro, and on the Balco
	// Transfer Hub it came back shifted without an error; the others were
	// confirmed only field by field (ISOLATED_RANGE_DEVICES).
	isolatedModels = map[string]bool{
		"ac200l": true, "ac240": true, "ac300": true, "ac500": true,
		"balcotrans": true, "ep500p": true, "pa030": true,
	}
	// spanOverride caps the registers per request below the default of 50
	// (BluettiDevice.max_span): a 31-register read failed twice on a real
	// Balco 260, and the FridgePower shares its IoT module (MAX_SPAN_OVERRIDES).
	spanOverride = map[string]int{"balco260": 20, "fp": 20}
	// wideFields are 32-bit although the maps give them one register; the
	// official register list gives them two (get_type, b_i_e and b_o_e).
	wideFields = map[string]bool{"b_i_e": true, "b_o_e": true}
	// nibbleFields are the low (false) and high (true) half-byte of 50267,
	// the DC and AC PV input counts (NIBBLE_FIELDS).
	nibbleFields = map[string]bool{"pv_dc_count": false, "pv_ac_count": true}
	// bitFields are one documented bit of a reserved register: the S Meter's
	// online flag (BIT_FLAG_FIELDS).
	bitFields = map[string]int{"d_status": 2}
	// refCurrentModels report a pack current b_c as its distance from 30000,
	// in 0.1 A; raw 0 is no value. Confirmed by BLUETTI support for the
	// Balco 260; the Balco 500 and EP2000 report a plain value
	// (REFERENCE_OFFSET_CURRENT_FIELDS, REFERENCE_OFFSET_CURRENT_EXEMPT).
	refCurrentModels = map[string]bool{"balco260": true, "fp": true}
	// optionalFields are not served by every firmware; each is read alone and
	// dropped on exception 2 (bluetti_device.py _OPTIONAL_FIELDS). The AC200L
	// grid voltage has been read on an AC200PL only.
	optionalFields = map[string]map[string]bool{
		"ac200l":   {"g_1_i_v": true},
		"balco260": {"d_working_mode": true},
	}
	// freshConnModels get a new TCP connection per read: S Meter firmware
	// before 300510150 serves its measurements only on the first read of a
	// connection (modbus/read.py; bluetti-modbus-tcp-slave #13).
	freshConnModels = map[string]bool{"smeter": true}
)

const (
	defaultSpan = 50
	// packFirst and packLast bound the "Each Pack Base Information" block.
	packFirst = 51200
	packLast  = 51249
	// Expansion packs answer at their own unit ids from 41; a Balco 260 takes
	// at most 5 of them (battery_pack.py, bluetti-modbus-tcp-slave #6).
	packUnitFirst = 41
	maxPack       = 6
)

// packUnit returns the unit id of battery pack n, or false when the model
// has no confirmed pack unit ids or n is out of range (battery_pack.py).
func packUnit(model string, n int) (byte, bool) {
	switch model {
	case "balco260", "balco500": // pack 1 is the station's own fields
		if n >= 2 && n <= maxPack {
			return byte(packUnitFirst + n - 2), true
		}
	case "fp": // pack 1 is the built-in battery, at its own unit
		if n >= 1 && n <= maxPack {
			return byte(packUnitFirst + n - 1), true
		}
	}
	return 0, false
}

// Option names of the enum fields, keyed by the maps' "options" value, from
// bluetti-modbus enums/. bluetti-registers' own enums.json is not used: it is
// keyed by title, lacks five of these, and numbers ups_working_mode
// differently from what units report.
var optionNames = map[string]map[uint64]string{
	"apex_charging_mode":   {0: "standard", 1: "silent", 2: "turbo", 4: "custom"},
	"balco_working_mode":   {1: "custom", 2: "self_consumption", 4: "backup"},
	"charging_mode":        {0: "standard", 1: "silent", 2: "turbo"},
	"pack_charging_status": {0: "idle", 1: "charging", 2: "discharging"},
	"ups_working_mode":     {1: "customized_ups", 2: "pv_priority_ups", 4: "standard_ups", 5: "time_control_ups"},
	"working_mode":         {1: "custom", 2: "self_consumption", 4: "backup", 5: "time_of_use"},
	"pv_type":              {0: "reserve", 1: "car", 2: "adapter", 3: "other", 100: "dc_pv", 101: "ac_pv"},
	"inverter_status": {
		0: "stop", 1: "off_grid", 2: "grid_connected_load", 3: "grid_connected_operation",
		4: "grid_connected_charging", 5: "grid_connected_discharging", 6: "inverter_fault",
		7: "abnormal_off_grid",
	},
}

// flagNames name the set bits of the fault and warning fields, where bit 0
// is the lowest bit of the first register (enums/inverter_fault.py,
// inverter_warning.py). It returns "" for a bit with no known code.
var flagNames = map[string]func(bit int) string{
	"inverter_fault": func(bit int) string {
		if bit <= 27 || bit >= 32 && bit <= 43 || bit >= 64 && bit <= 76 {
			return fmt.Sprintf("E%03d", bit+1)
		}
		return ""
	},
	"inverter_warning": func(bit int) string {
		if bit <= 8 || bit == 14 || bit == 16 || bit == 17 {
			return fmt.Sprintf("E%03d", 113+bit)
		}
		return ""
	},
}

// A field is one entry of a register map, with its corrections applied.
type field struct {
	Name    string   `json:"name"`
	Address int      `json:"address"`
	Content string   `json:"content"`
	Length  int      `json:"length"`
	Options string   `json:"options"`
	Unit    string   `json:"unit"`
	Scale   *float64 `json:"scale"`
	Offset  float64  `json:"offset"`

	count      int  // registers read
	optional   bool // read alone, dropped on exception 2
	refCurrent bool // b_c around 30000
}

// A request reads count registers from addr and decodes fields from them.
type request struct {
	addr, count int
	optional    bool
	fields      []*field
}

func (r request) end() int { return r.addr + r.count - 1 }

// A model is a loaded register map.
type model struct {
	id        string
	fields    []*field // by address
	byName    map[string]*field
	plan      []request
	packPlan  []request // nil when the model has no pack unit ids
	freshConn bool
}

// models loads the embedded maps once. They are fixed when the program is
// built, so a map that does not load is a bug, caught by the tests.
var models = sync.OnceValue(func() map[string]*model {
	ms := make(map[string]*model, len(products))
	for id := range products {
		m, err := loadModel(id)
		if err != nil {
			panic(err)
		}
		ms[id] = m
	}
	return ms
})

func loadModel(id string) (*model, error) {
	data, err := mapFiles.ReadFile(path.Join("maps", id+".json"))
	if err != nil {
		return nil, err
	}
	var doc struct {
		Fields []*field `json:"fields"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("modbus: map %s: %w", id, err)
	}
	m := &model{id: id, byName: make(map[string]*field), freshConn: freshConnModels[id]}
	for _, f := range doc.Fields {
		f.count, err = registerCount(f)
		if err != nil {
			return nil, fmt.Errorf("modbus: map %s: %w", id, err)
		}
		f.optional = optionalFields[id][f.Name]
		f.refCurrent = f.Name == "b_c" && refCurrentModels[id]
		if f.Content == "enum" && optionNames[f.Options] == nil && flagNames[f.Options] == nil {
			return nil, fmt.Errorf("modbus: map %s: field %s: unknown options %q", id, f.Name, f.Options)
		}
		if m.byName[f.Name] != nil {
			return nil, fmt.Errorf("modbus: map %s: field %s twice", id, f.Name)
		}
		m.byName[f.Name] = f
		m.fields = append(m.fields, f)
	}
	slices.SortStableFunc(m.fields, func(a, b *field) int { return a.Address - b.Address })

	span := cmp.Or(spanOverride[id], defaultSpan)
	m.plan = planRequests(m.fields, isolatedModels[id], span)
	if _, ok := packUnit(id, maxPack); ok {
		var pack []*field
		for _, f := range m.fields {
			if f.Address >= packFirst && f.Address <= packLast {
				pack = append(pack, f)
			}
		}
		m.packPlan = planRequests(pack, isolatedModels[id], span)
	}
	return m, nil
}

// registerCount is a field's width in registers: the map's length, or the
// width its content type implies, with the wide-field correction.
func registerCount(f *field) (int, error) {
	if wideFields[f.Name] && f.Length <= 1 {
		return 2, nil
	}
	switch f.Content {
	case "uint", "int", "uint16", "int16", "bool", "enum":
		return max(f.Length, 1), nil
	case "uint32", "float32", "version", "version2":
		return max(f.Length, 2), nil
	case "serial":
		return max(f.Length, 4), nil
	case "string", "string_swapped":
		if f.Length < 1 {
			return 0, fmt.Errorf("field %s: string without a length", f.Name)
		}
		return f.Length, nil
	}
	return 0, fmt.Errorf("field %s: unknown content %q", f.Name, f.Content)
}

// planRequests groups fields, sorted by address, into requests: one per
// field span on an isolated model; otherwise contiguous fields joined up to
// span registers, never across a register no field covers. Fields with the
// same registers share a request, and an optional field is always alone.
func planRequests(fields []*field, isolated bool, span int) []request {
	var plan []request
	for _, f := range fields {
		if n := len(plan); n > 0 {
			last := &plan[n-1]
			fEnd := f.Address + f.count - 1
			sameSpan := f.Address == last.addr && fEnd == last.end()
			joinable := !isolated && !f.optional && !last.optional &&
				f.Address <= last.end()+1 && max(fEnd, last.end())-last.addr+1 <= span
			if sameSpan && f.optional == last.optional || joinable {
				last.count = max(fEnd, last.end()) - last.addr + 1
				last.fields = append(last.fields, f)
				continue
			}
		}
		plan = append(plan, request{addr: f.Address, count: f.count, optional: f.optional, fields: []*field{f}})
	}
	return plan
}

// A Reading is the decoded value of one field.
type Reading struct {
	Name    string  // the field name in the register map, e.g. "ac_o_p_total"
	Address int     // the field's first register
	Value   float64 // the number after scale and offset; an enum's code; 1 or 0 for a flag; the count of set bits for a fault or warning field
	Text    string  // a string, a version, a serial number in decimal, or the names of an enum's code or set bits; "" for a plain number
	Unit    string  // the unit, such as "W", "kWh" or "%"; "" when the map gives none
}

// decode decodes f from regs, the registers of its own span. It reports
// false when the field carries no value (a Balco pack current of raw 0).
func (f *field) decode(regs []uint16) (Reading, bool) {
	r := Reading{Name: f.Name, Address: f.Address, Unit: f.Unit}
	scale := 1.0
	if f.Scale != nil {
		scale = *f.Scale
	}
	number := func(v float64) float64 { return v*scale + f.Offset }

	if half, ok := nibbleFields[f.Name]; ok {
		shift := 0
		if half {
			shift = 4
		}
		r.Value = float64(regs[0] >> shift & 0xF)
		return r, true
	}
	if bit, ok := bitFields[f.Name]; ok {
		r.Value = float64(regs[0] >> bit & 1)
		return r, true
	}
	if f.refCurrent {
		if regs[0] == 0 {
			return r, false
		}
		r.Value = math.Abs(float64(regs[0])-30000) * 0.1
		return r, true
	}

	switch f.Content {
	case "string":
		r.Text = asciiText(regs, false)
	case "string_swapped":
		r.Text = asciiText(regs, true)
	case "version":
		v := wordsLE(regs)
		r.Value = float64(v)
		r.Text = fmt.Sprintf("%d.%02d.%02d", v/10000, v/100%100, v%100)
	case "version2":
		v := wordsLE(regs)
		r.Value = float64(v)
		r.Text = fmt.Sprintf("%d.%02d", v/100, v%100)
	case "serial":
		v := wordsLE(regs)
		r.Value = float64(v)
		r.Text = strconv.FormatUint(v, 10)
	case "enum":
		if name := flagNames[f.Options]; name != nil {
			var set []string
			for i, w := range regs {
				for b := range 16 {
					if w>>b&1 == 0 {
						continue
					}
					code := name(16*i + b)
					if code == "" {
						code = "bit " + strconv.Itoa(16*i+b)
					}
					set = append(set, code)
				}
			}
			r.Value = float64(len(set))
			r.Text = strings.Join(set, " ")
			break
		}
		code := wordsLE(regs)
		r.Value = float64(code)
		r.Text = optionNames[f.Options][code]
	case "float32":
		r.Value = number(float64(math.Float32frombits(uint32(regs[1])<<16 | uint32(regs[0]))))
	case "int", "int16":
		v := float64(wordsLE(regs))
		if width := 16 * len(regs); regs[len(regs)-1]&0x8000 != 0 {
			v -= math.Exp2(float64(width)) // two's complement
		}
		r.Value = number(v)
	default: // uint, uint16, uint32, bool
		r.Value = number(float64(wordsLE(regs)))
	}
	return r, true
}

// wordsLE joins up to four registers, least significant word first.
func wordsLE(regs []uint16) uint64 {
	var v uint64
	for i, w := range regs[:min(len(regs), 4)] {
		v |= uint64(w) << (16 * i)
	}
	return v
}

// asciiText decodes two ASCII characters per register, the low byte first,
// or the high byte first when swapped, and drops NUL bytes: an odd-length
// string leaves one inside, as "PA030" does in its third register.
func asciiText(regs []uint16, swapped bool) string {
	b := make([]byte, 0, 2*len(regs))
	for _, w := range regs {
		if swapped {
			b = binary.BigEndian.AppendUint16(b, w)
		} else {
			b = binary.LittleEndian.AppendUint16(b, w)
		}
	}
	return strings.ReplaceAll(string(b), "\x00", "")
}
