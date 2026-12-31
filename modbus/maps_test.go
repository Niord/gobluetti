package modbus

import (
	"bufio"
	"flag"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/plans.golden")

func TestModels(t *testing.T) {
	ms := Models()
	if len(ms) != 12 {
		t.Fatalf("Models() lists %d models, want 12", len(ms))
	}
	got := map[string][]string{}
	for _, m := range ms {
		got[m.ID] = m.Products
	}
	for id, want := range map[string][]string{
		"ac200l": {"AC200L", "AC200PL"},
		"pa030":  {"Apex 300"},
		"smeter": {"S Meter"},
	} {
		if !slices.Equal(got[id], want) {
			t.Errorf("Models() %s products = %q, want %q", id, got[id], want)
		}
	}
	ms[0].Products[0] = "changed"
	if Models()[0].Products[0] == "changed" {
		t.Error("Models() shares its product slices with the caller")
	}
}

func TestMapsLoad(t *testing.T) {
	for _, m := range Models() {
		if _, err := loadModel(m.ID); err != nil {
			t.Errorf("loadModel(%s) error = %v", m.ID, err)
		}
	}
}

// kindOf names how a field decodes, in the terms of the bluetti-modbus fixture.
func kindOf(f *field) string {
	if f.refCurrent {
		return "refcurrent"
	}
	if _, ok := nibbleFields[f.Name]; ok {
		return "nibble"
	}
	if _, ok := bitFields[f.Name]; ok {
		return "bit"
	}
	switch f.Content {
	case "version", "version2", "string", "string_swapped", "enum":
		return f.Content
	case "float32":
		return "float"
	case "int", "int16":
		return "int"
	}
	return "uint" // uint, uint16, uint32, bool, serial
}

// TestMatchesBluettiModbus compares every field's width and decoding with the
// profiles bluetti-modbus f219f00 builds from the same register maps.
func TestMatchesBluettiModbus(t *testing.T) {
	f, err := os.Open("testdata/bluetti-modbus-f219f00.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }() // read only
	seen := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		var id, name, kind string
		var width int
		if _, err := fmt.Sscan(line, &id, &name, &width, &kind); err != nil {
			t.Fatalf("fixture line %q: %v", line, err)
		}
		m := models()[id]
		if m == nil {
			t.Errorf("fixture model %s is not supported", id)
			continue
		}
		fld := m.byName[name]
		if fld == nil {
			t.Errorf("%s: fixture field %s is not in the map", id, name)
			continue
		}
		seen++
		if got := kindOf(fld); got != kind {
			t.Errorf("%s %s decodes as %s, bluetti-modbus as %s", id, name, got, kind)
		}
		if fld.count == width {
			continue
		}
		// Known differences, design.md decision 2: bluetti-modbus reads only the
		// low register of the EP2000's 2-register fields and of the 3-register
		// pack error word; we read the width the map gives.
		ep2000Wide := id == "ep2000" && width == 1 && fld.count == 2 && fld.Length == 2
		packError := name == "b_error" && width == 1 && fld.count == 3
		if !ep2000Wide && !packError {
			t.Errorf("%s %s is %d registers, bluetti-modbus reads %d", id, name, fld.count, width)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, m := range models() {
		total += len(m.fields)
	}
	if seen != total {
		t.Errorf("fixture covers %d fields, the maps have %d", seen, total)
	}
}

// TestPlanRules checks every model's plan against design.md decision 4.
func TestPlanRules(t *testing.T) {
	for id, m := range models() {
		span := cmpOrInt(spanOverride[id], defaultSpan)
		covered := map[int]bool{}
		for _, f := range m.fields {
			for a := range f.count {
				covered[f.Address+a] = true
			}
		}
		planned := 0
		for _, r := range m.plan {
			planned += len(r.fields)
			if r.count > span {
				t.Errorf("%s: request %d+%d exceeds the span of %d", id, r.addr, r.count, span)
			}
			for a := r.addr; a <= r.end(); a++ {
				if !covered[a] {
					t.Errorf("%s: request %d+%d reads register %d, which no field covers", id, r.addr, r.count, a)
				}
			}
			for _, f := range r.fields {
				if f.Address < r.addr || f.Address+f.count-1 > r.end() {
					t.Errorf("%s: field %s outside its request %d+%d", id, f.Name, r.addr, r.count)
				}
				if isolatedModels[id] && (f.Address != r.addr || f.count != r.count) {
					t.Errorf("%s: isolated model reads %s within %d+%d", id, f.Name, r.addr, r.count)
				}
				if f.optional && len(r.fields) != 1 {
					t.Errorf("%s: optional field %s shares request %d+%d", id, f.Name, r.addr, r.count)
				}
			}
		}
		if planned != len(m.fields) {
			t.Errorf("%s: plan reads %d fields, the map has %d", id, planned, len(m.fields))
		}
	}
}

func cmpOrInt(v, fallback int) int {
	if v != 0 {
		return v
	}
	return fallback
}

func TestPlanScenarios(t *testing.T) {
	requestOf := func(id, name string) request {
		for _, r := range models()[id].plan {
			for _, f := range r.fields {
				if f.Name == name {
					return r
				}
			}
		}
		t.Fatalf("%s has no field %s", id, name)
		return request{}
	}
	if a, b := requestOf("balcotrans", "d_ver_arm"), requestOf("balcotrans", "d_ver_dsp"); a.addr == b.addr {
		t.Errorf("balcotrans reads 50210 and 50212 in one request %d+%d", a.addr, a.count)
	}
	if a, b := requestOf("pa030", "ac_o_p_total"), requestOf("pa030", "pv_i_p_total"); a.addr == b.addr {
		t.Errorf("pa030 reads 50002 and 50004 in one request %d+%d", a.addr, a.count)
	}
	for _, r := range models()["ep2000"].plan {
		if r.addr <= 50275 && r.end() >= 50288 {
			t.Errorf("ep2000 request %d+%d spans the gap 50276-50287", r.addr, r.count)
		}
	}
	// 50001-50019 is 19 registers; the next field, 50020-50021, would make 21.
	if r := requestOf("balco260", "d_num_inverters"); r.addr != 50001 || r.count != 19 {
		t.Errorf("balco260 first request = %d+%d, want 50001+19", r.addr, r.count)
	}
	if r := requestOf("pa030", "pv_dc_count"); !slices.ContainsFunc(r.fields, func(f *field) bool { return f.Name == "pv_ac_count" }) {
		t.Errorf("pa030 reads the two halves of 50267 with separate requests")
	}
}

// TestPlanGolden pins every model's plan, so that a map or correction update
// shows its effect as a diff. Run with -update to rewrite it.
func TestPlanGolden(t *testing.T) {
	var b strings.Builder
	for _, m := range Models() {
		md := models()[m.ID]
		fmt.Fprintf(&b, "%s: %d fields, %d requests\n", m.ID, len(md.fields), len(md.plan))
		for _, r := range md.plan {
			var names []string
			for _, f := range r.fields {
				names = append(names, fmt.Sprintf("%s(%s/%d)", f.Name, kindOf(f), f.count))
			}
			opt := ""
			if r.optional {
				opt = " optional"
			}
			fmt.Fprintf(&b, "  %d+%d%s: %s\n", r.addr, r.count, opt, strings.Join(names, " "))
		}
		if md.packPlan != nil {
			fmt.Fprintf(&b, "  pack: %d requests\n", len(md.packPlan))
		}
	}
	const golden = "testdata/plans.golden"
	if *update {
		if err := os.WriteFile(golden, []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (run go test -update once)", err)
	}
	if got := b.String(); got != string(want) {
		t.Errorf("plans differ from %s; review and rerun with -update:\n%s", golden, firstDiff(string(want), got))
	}
}

func firstDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := range max(len(w), len(g)) {
		var wl, gl string
		if i < len(w) {
			wl = w[i]
		}
		if i < len(g) {
			gl = g[i]
		}
		if wl != gl {
			return fmt.Sprintf("line %d:\n-%s\n+%s", i+1, wl, gl)
		}
	}
	return ""
}

func TestDecode(t *testing.T) {
	tests := []struct {
		model, field string
		regs         []uint16
		value        float64
		text         string
		noValue      bool
	}{
		// Spec scenarios.
		{model: "pa030", field: "ac_o_p_total", regs: []uint16{527}, value: 527},
		{model: "pa030", field: "g_i_p_total", regs: []uint16{0xFF9C}, value: -100},
		{model: "pa030", field: "ac_o_e_total", regs: []uint16{0x15C4, 0}, value: 557.2},
		{model: "ep2000", field: "b_t_avg", regs: []uint16{62}, value: 22},
		{model: "pa030", field: "d_inverter_type", regs: []uint16{0x5041, 0x3033, 0x0030, 0, 0, 0}, text: "PA030"},
		{model: "pa030", field: "d_ver_arm", regs: []uint16{0x5D01, 0x0003}, value: 220417, text: "2204.17"},
		{model: "pa030", field: "d_inverter_warning", regs: []uint16{0x0081, 0, 0, 0}, value: 2, text: "E113 E120"},
		{model: "pa030", field: "d_inverter_warning", regs: []uint16{0x4000, 0, 0, 0}, value: 1, text: "E127"},
		{model: "pa030", field: "d_charging_mode", regs: []uint16{3}, value: 3},
		{model: "balco260", field: "b_c", regs: []uint16{30123}, value: 12.3},
		{model: "balco260", field: "b_c", regs: []uint16{29877}, value: 12.3},
		{model: "balco260", field: "b_c", regs: []uint16{0}, noValue: true},
		// One per content type and correction.
		{model: "pa030", field: "ac_o_switch", regs: []uint16{1}, value: 1},                                                    // bool
		{model: "pa030", field: "b_status", regs: []uint16{1}, value: 1, text: "charging"},                                     // enum
		{model: "balco260", field: "d_inverter_type", regs: []uint16{0x6142, 0x636C, 0x326F, 0x3036, 0, 0}, text: "Balco260"},  // string, low byte first
		{model: "balco260", field: "d_ver_arm", regs: []uint16{0x4F70, 0x0001}, value: 85872, text: "8.58.72"},                 // version
		{model: "pa030", field: "d_serial", regs: []uint16{0x0001, 0x0002, 0, 0}, value: 131073, text: "131073"},               // serial
		{model: "smeter", field: "ac_a_v", regs: []uint16{0x0000, 0x4365}, value: 229},                                         // float32, low word first
		{model: "balco260", field: "g_i_p_total", regs: []uint16{0xFF38, 0xFFFF}, value: -200},                                 // int, 2 registers
		{model: "balco260", field: "b_i_e", regs: []uint16{0x0000, 0x0001}, value: 65536},                                      // widened to 32 bits
		{model: "balco260", field: "d_inverter_fault", regs: []uint16{0, 0, 0x0001, 0, 0x8000}, value: 2, text: "E033 bit 79"}, // bit 79 has no code
		{model: "pa030", field: "pv_dc_count", regs: []uint16{0x0021}, value: 1},
		{model: "pa030", field: "pv_ac_count", regs: []uint16{0x0021}, value: 2},
		{model: "smeter", field: "d_status", regs: []uint16{0x0004}, value: 1},
		{model: "smeter", field: "d_status", regs: []uint16{0x0003}, value: 0},
	}
	for _, tt := range tests {
		t.Run(tt.model+"_"+tt.field, func(t *testing.T) {
			f := models()[tt.model].byName[tt.field]
			if f == nil {
				t.Fatalf("%s has no field %s", tt.model, tt.field)
			}
			r, ok := f.decode(tt.regs)
			if ok == tt.noValue {
				t.Fatalf("decode(%s %s, % X) ok = %t, want %t", tt.model, tt.field, tt.regs, ok, !tt.noValue)
			}
			if tt.noValue {
				return
			}
			if math.Abs(r.Value-tt.value) > 1e-9 || r.Text != tt.text {
				t.Errorf("decode(%s %s, % X) = %v %q, want %v %q", tt.model, tt.field, tt.regs, r.Value, r.Text, tt.value, tt.text)
			}
		})
	}
}
