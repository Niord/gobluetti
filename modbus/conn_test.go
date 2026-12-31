package modbus

import (
	"context"
	"errors"
	"io"
	"math"
	"net"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestDialUnknownModel(t *testing.T) {
	s := newFakeStation(nil)
	addr := s.listen(t)
	if _, err := Dial(t.Context(), addr, "el300"); !errors.Is(err, ErrUnsupportedModel) {
		t.Fatalf("Dial(%q, el300) error = %v, want ErrUnsupportedModel", addr, err)
	}
	c, err := Dial(t.Context(), addr, "pa030")
	if err != nil {
		t.Fatalf("Dial(%q, pa030) error = %v", addr, err)
	}
	if err := c.Close(); err != nil {
		t.Errorf("Close() = %v", err)
	}
	<-s.closed // the pa030 connection was accepted and is gone
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.accepts != 1 {
		t.Errorf("connections accepted = %d, want 1 (none for the unknown model)", s.accepts)
	}
}

func TestWithPort(t *testing.T) {
	tests := []struct{ in, want string }{
		{"192.0.2.10", "192.0.2.10:502"},
		{"192.0.2.10:1502", "192.0.2.10:1502"},
		{"station.lan", "station.lan:502"},
		{"fe80::1", "[fe80::1]:502"},
		{"[fe80::1]", "[fe80::1]:502"},
		{"[fe80::1]:1502", "[fe80::1]:1502"},
	}
	for _, tt := range tests {
		if got := withPort(tt.in); got != tt.want {
			t.Errorf("withPort(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestDialFails(t *testing.T) {
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	refused := ln.Addr().String()
	_ = ln.Close() // nothing listens there now

	if _, err := Dial(t.Context(), refused, "pa030"); err == nil {
		t.Errorf("Dial(%q) on a closed port error = nil, want an error", refused)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Dial(ctx, "192.0.2.10", "pa030"); !errors.Is(err, context.Canceled) {
		t.Errorf("Dial with a cancelled context error = %v, want context.Canceled", err)
	}
}

func dialFake(t *testing.T, s *fakeStation, model string) *Conn {
	t.Helper()
	c, err := Dial(t.Context(), s.listen(t), model)
	if err != nil {
		t.Fatalf("Dial(%s) error = %v", model, err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func readingsByName(rs []Reading) map[string]Reading {
	m := make(map[string]Reading, len(rs))
	for _, r := range rs {
		m[r.Name] = r
	}
	return m
}

func TestReadPA030(t *testing.T) {
	s := newFakeStation(map[byte]map[uint16]uint16{1: imageOf(t, "pa030", probePA030)})
	c := dialFake(t, s, "pa030")
	rs, err := c.Read(t.Context())
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if len(rs) != len(models()["pa030"].fields) {
		t.Errorf("Read() returned %d readings, want one per field (%d)", len(rs), len(models()["pa030"].fields))
	}
	for i := 1; i < len(rs); i++ {
		if rs[i].Address < rs[i-1].Address {
			t.Errorf("Read() readings out of address order: %s@%d after %s@%d", rs[i].Name, rs[i].Address, rs[i-1].Name, rs[i-1].Address)
		}
	}
	got := readingsByName(rs)
	for _, want := range []Reading{
		{Name: "ac_o_p_total", Address: 50002, Value: 527, Unit: "W"},
		{Name: "d_inverter_type", Address: 50200, Text: "PA030"},
		{Name: "b_soc_total", Address: 51004, Value: 81, Unit: "%"},
		{Name: "b_status", Address: 51006, Value: 2, Text: "discharging"},
	} {
		if g := got[want.Name]; g != want {
			t.Errorf("Read() %s = %+v, want %+v", want.Name, g, want)
		}
	}
	for _, f := range s.seen() {
		if f.function != readHolding || f.unit != 1 {
			t.Errorf("frame %+v: want function 3 on unit 1", f)
		}
	}
	if n := len(s.seen()); n != len(models()["pa030"].plan) {
		t.Errorf("Read() sent %d requests, want %d (the plan)", n, len(models()["pa030"].plan))
	}
}

func TestReadSubset(t *testing.T) {
	s := newFakeStation(map[byte]map[uint16]uint16{1: imageOf(t, "pa030", probePA030)})
	c := dialFake(t, s, "pa030")
	rs, err := c.Read(t.Context(), "b_soc_total", "ac_o_p_total")
	if err != nil {
		t.Fatalf("Read(b_soc_total, ac_o_p_total) error = %v", err)
	}
	if len(rs) != 2 || rs[0].Name != "ac_o_p_total" || rs[1].Name != "b_soc_total" {
		t.Errorf("Read(b_soc_total, ac_o_p_total) = %+v, want the two fields in address order", rs)
	}
	if n := len(s.seen()); n != 2 {
		t.Errorf("Read(b_soc_total, ac_o_p_total) sent %d requests, want 2", n)
	}

	if _, err := c.Read(t.Context(), "ac_o_p_total", "b_soc_avg"); err == nil || !strings.Contains(err.Error(), "b_soc_avg") {
		t.Errorf("Read(b_soc_avg) error = %v, want an error naming b_soc_avg", err)
	}
	if n := len(s.seen()); n != 2 {
		t.Errorf("Read with an unknown name sent %d more requests, want 0", n-2)
	}
}

func TestReadOptionalField(t *testing.T) {
	img := imageOf(t, "balco260", map[uint16]uint16{51220: 30010}) // b_c of raw 0 has no value
	delete(img, 57020)                                             // a firmware without the working mode answers exception 2
	s := newFakeStation(map[byte]map[uint16]uint16{1: img})
	c := dialFake(t, s, "balco260")
	rs, err := c.Read(t.Context())
	if err != nil {
		t.Fatalf("Read() without 57020 error = %v, want nil", err)
	}
	got := readingsByName(rs)
	if _, ok := got["d_working_mode"]; ok {
		t.Errorf("Read() without 57020 returned d_working_mode")
	}
	if len(rs) != len(models()["balco260"].fields)-1 {
		t.Errorf("Read() without 57020 returned %d readings, want %d", len(rs), len(models()["balco260"].fields)-1)
	}
}

func TestReadAC200LGridVoltage(t *testing.T) {
	served := imageOf(t, "ac200l", map[uint16]uint16{50236: 231})
	missing := imageOf(t, "ac200l", nil)
	delete(missing, 50236)
	total := len(models()["ac200l"].fields)
	tests := []struct {
		name  string
		regs  map[uint16]uint16
		want  Reading // zero: no reading
		count int
	}{
		{name: "served", regs: served, want: Reading{Name: "g_1_i_v", Address: 50236, Value: 231, Unit: "V"}, count: total},
		{name: "exception 2", regs: missing, count: total - 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := dialFake(t, newFakeStation(map[byte]map[uint16]uint16{1: tt.regs}), "ac200l")
			rs, err := c.Read(t.Context())
			if err != nil {
				t.Fatalf("Read() error = %v", err)
			}
			if got := readingsByName(rs)["g_1_i_v"]; got != tt.want || len(rs) != tt.count {
				t.Errorf("Read() g_1_i_v = %+v of %d readings, want %+v of %d", got, len(rs), tt.want, tt.count)
			}
		})
	}
}

func TestReadBalco500Fields(t *testing.T) {
	s := newFakeStation(map[byte]map[uint16]uint16{1: imageOf(t, "balco500", nil)})
	c := dialFake(t, s, "balco500")
	if _, err := c.Read(t.Context(), "b_soc_total"); err == nil || !strings.Contains(err.Error(), "b_soc_total") {
		t.Errorf("Read(b_soc_total) error = %v, want an error naming b_soc_total", err)
	}
	if n := len(s.seen()); n != 0 {
		t.Errorf("Read(b_soc_total) sent %d requests, want 0", n)
	}
	rs, err := c.Read(t.Context())
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	got := readingsByName(rs)
	for _, name := range []string{"b_soc", "b_v_total", "b_c_total"} {
		if _, ok := got[name]; !ok {
			t.Errorf("Read() has no %s", name)
		}
	}
	for _, name := range []string{
		"g_i_p_local", "ac_o_p_local", "g_i_e_local", "ac_o_e_local", "d_self_consumption",
		"g_1_i_c", "ac_1_o_c", "d_num_battery_packs", "b_soc_total", "b_soh_total", "b_status",
		"b_time_to_full_total", "b_time_to_empty_total", "b_time_to_full", "b_time_to_empty",
	} {
		if r, ok := got[name]; ok {
			t.Errorf("Read() returned %+v, which a Balco 500 does not serve", r)
		}
	}
}

func TestReadExceptionKeepsConn(t *testing.T) {
	s := newFakeStation(map[byte]map[uint16]uint16{1: imageOf(t, "pa030", probePA030)})
	s.exc[50002] = 4
	c := dialFake(t, s, "pa030")
	_, err := c.Read(t.Context(), "ac_o_p_total")
	if exc, ok := errors.AsType[*ExceptionError](err); !ok || exc.Code != 4 {
		t.Fatalf("Read(ac_o_p_total) error = %v, want *ExceptionError code 4", err)
	}
	if _, err := c.Read(t.Context(), "b_soc_total"); err != nil {
		t.Errorf("Read after an exception error = %v, want nil", err)
	}
	if n := len(s.seen()); n != 2 {
		t.Errorf("requests sent = %d, want 2", n)
	}
}

func TestReadTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, station := net.Pipe()
		var received int64
		var wg sync.WaitGroup
		wg.Go(func() { // reads every byte and never answers
			received, _ = io.Copy(io.Discard, station)
		})
		c := &Conn{model: models()["pa030"], address: "pipe", nc: client}

		start := time.Now()
		_, err := c.Read(t.Context(), "ac_o_p_total")
		if err == nil {
			t.Fatal("Read() with no answer error = nil, want a timeout")
		}
		if elapsed := time.Since(start); elapsed != requestTimeout {
			t.Errorf("Read() gave up after %v, want %v", elapsed, requestTimeout)
		}
		if _, err := c.Read(t.Context(), "ac_o_p_total"); !errors.Is(err, errClosed) {
			t.Errorf("Read() after a timeout error = %v, want errClosed", err)
		}
		_ = station.Close()
		wg.Wait()
		if received != 12 {
			t.Errorf("station received %d bytes, want 12 (one request, no retry)", received)
		}
	})
}

func TestReadContextCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, station := net.Pipe()
		var wg sync.WaitGroup
		wg.Go(func() { _, _ = io.Copy(io.Discard, station) })
		c := &Conn{model: models()["pa030"], address: "pipe", nc: client}

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, err := c.Read(ctx, "ac_o_p_total")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Read() past the context deadline error = %v, want context.DeadlineExceeded", err)
		}
		_ = station.Close()
		wg.Wait()
	})
}

func TestReadAfterClose(t *testing.T) {
	s := newFakeStation(map[byte]map[uint16]uint16{1: imageOf(t, "pa030", probePA030)})
	c := dialFake(t, s, "pa030")
	if err := c.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	if _, err := c.Read(t.Context()); !errors.Is(err, errClosed) {
		t.Errorf("Read() after Close error = %v, want errClosed", err)
	}
	if n := len(s.seen()); n != 0 {
		t.Errorf("requests sent after Close = %d, want 0", n)
	}
}

func TestReadSMeterFreshConnection(t *testing.T) {
	s := newFakeStation(map[byte]map[uint16]uint16{1: imageOf(t, "smeter", nil)})
	c := dialFake(t, s, "smeter")
	for i := range 2 {
		if _, err := c.Read(t.Context(), "d_status"); err != nil {
			t.Fatalf("Read() #%d error = %v", i+1, err)
		}
		select {
		case <-s.closed:
		case <-time.After(5 * time.Second):
			t.Fatalf("Read() #%d left its connection open", i+1)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.accepts != 2 {
		t.Errorf("connections for two reads = %d, want 2", s.accepts)
	}
}

func TestReadConcurrent(t *testing.T) {
	s := newFakeStation(map[byte]map[uint16]uint16{1: imageOf(t, "pa030", probePA030)})
	c := dialFake(t, s, "pa030")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := c.Read(t.Context(), "ac_o_p_total", "b_soc_total"); err != nil {
				t.Errorf("concurrent Read() error = %v", err)
			}
		})
	}
	wg.Wait()
}

func TestPack(t *testing.T) {
	packImage := func(t *testing.T, model string, values map[uint16]uint16) map[uint16]uint16 {
		img := map[uint16]uint16{}
		for a, v := range imageOf(t, model, values) {
			if a >= packFirst && a <= packLast {
				img[a] = v
			}
		}
		return img
	}
	reporting := map[uint16]uint16{51200: 0x6142, 51201: 0x636C, 51202: 0x326F, 51203: 0x3036, 51219: 532, 51221: 76}
	s := newFakeStation(map[byte]map[uint16]uint16{
		41: packImage(t, "balco260", reporting),
		42: packImage(t, "balco260", nil), // asleep: zeros, serial included
	})
	c := dialFake(t, s, "balco260")

	rs, err := c.Pack(t.Context(), 2)
	if err != nil {
		t.Fatalf("Pack(2) error = %v", err)
	}
	got := readingsByName(rs)
	if got["b_type"].Text != "Balco260" || got["b_soc"].Value != 76 {
		t.Errorf("Pack(2) b_type = %q, b_soc = %v, want Balco260 and 76", got["b_type"].Text, got["b_soc"].Value)
	}
	for _, f := range s.seen() {
		if f.unit != 41 || f.addr < packFirst || int(f.addr)+int(f.count)-1 > packLast {
			t.Errorf("Pack(2) frame %+v: want unit 41 and registers within %d-%d", f, packFirst, packLast)
		}
	}
	if _, err := c.Pack(t.Context(), 3); !errors.Is(err, ErrNoPack) {
		t.Errorf("Pack(3) of a sleeping pack error = %v, want ErrNoPack", err)
	}

	before := len(s.seen())
	for _, n := range []int{1, 7} {
		if _, err := c.Pack(t.Context(), n); !errors.Is(err, ErrNotSupported) {
			t.Errorf("Pack(%d) on balco260 error = %v, want ErrNotSupported", n, err)
		}
	}
	if n := len(s.seen()) - before; n != 0 {
		t.Errorf("refused Pack calls sent %d requests, want 0", n)
	}
}

func TestPackFridgePower(t *testing.T) {
	img := map[uint16]uint16{}
	for a, v := range imageOf(t, "fp", map[uint16]uint16{51219: 2650}) {
		if a >= packFirst && a <= packLast {
			img[a] = v
		}
	}
	s := newFakeStation(map[byte]map[uint16]uint16{41: img})
	c := dialFake(t, s, "fp")
	rs, err := c.Pack(t.Context(), 1)
	if err != nil {
		t.Fatalf("Pack(1) on fp error = %v", err)
	}
	if v := readingsByName(rs)["b_v"].Value; math.Abs(v-26.5) > 1e-9 {
		t.Errorf("Pack(1) on fp b_v = %v, want 26.5", v)
	}
}

func TestPackNotSupported(t *testing.T) {
	for _, model := range []string{"pa030", "ac500", "ep2000"} {
		s := newFakeStation(nil)
		c := dialFake(t, s, model)
		if _, err := c.Pack(t.Context(), 2); !errors.Is(err, ErrNotSupported) {
			t.Errorf("Pack(2) on %s error = %v, want ErrNotSupported", model, err)
		}
		if n := len(s.seen()); n != 0 {
			t.Errorf("Pack(2) on %s sent %d requests, want 0", model, n)
		}
	}
}
