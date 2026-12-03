package main

import (
	"encoding/binary"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeStation answers every read on unit 1 with the given registers, and 0
// for the rest. It returns its address.
func fakeStation(t *testing.T, regs map[uint16]uint16) string {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	var wg sync.WaitGroup
	t.Cleanup(func() {
		_ = ln.Close() // ends the accept loop
		wg.Wait()
	})
	wg.Go(func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Go(func() {
				defer func() { _ = nc.Close() }() // the client went away
				var req [12]byte
				for {
					if _, err := io.ReadFull(nc, req[:]); err != nil {
						return
					}
					addr, count := binary.BigEndian.Uint16(req[8:]), binary.BigEndian.Uint16(req[10:])
					b := append([]byte(nil), req[:4]...)
					b = binary.BigEndian.AppendUint16(b, 3+2*count)
					b = append(b, req[6], req[7], byte(2*count)) //nolint:gosec // G115: at most 50 registers
					for a := range count {
						b = binary.BigEndian.AppendUint16(b, regs[addr+a])
					}
					if _, err := nc.Write(b); err != nil {
						return
					}
				}
			})
		}
	})
	return ln.Addr().String()
}

func TestRunModels(t *testing.T) {
	var out strings.Builder
	if err := run(t.Context(), []string{"models"}, &out, io.Discard); err != nil {
		t.Fatalf("run(models) error = %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 12 {
		t.Errorf("run(models) printed %d lines, want 12:\n%s", len(lines), out.String())
	}
	if !strings.Contains(out.String(), "pa030\tApex 300\n") || !strings.Contains(out.String(), "ac200l\tAC200L, AC200PL\n") {
		t.Errorf("run(models) = %q, want pa030 with Apex 300 and ac200l with AC200L, AC200PL", out.String())
	}
}

func TestRunRead(t *testing.T) {
	addr := fakeStation(t, map[uint16]uint16{
		50002: 527, 50012: 0x15C4,
		50200: 0x5041, 50201: 0x3033, 50202: 0x0030,
		50206: 0x1234, 50207: 0x5678, // serial number
		51004: 81, 51006: 2,
	})
	var out strings.Builder
	if err := run(t.Context(), []string{"pa030", addr}, &out, io.Discard); err != nil {
		t.Fatalf("run(pa030) error = %v", err)
	}
	for _, line := range []string{
		"ac_o_p_total: 527 W\n",
		"ac_o_e_total: 557.2 kWh\n",
		"d_inverter_type: PA030\n",
		"b_soc_total: 81 %\n",
		"b_status: discharging\n",
	} {
		if !strings.Contains(out.String(), line) {
			t.Errorf("run(pa030) output lacks %q", line)
		}
	}
	if strings.Contains(out.String(), "serial") {
		t.Errorf("run(pa030) printed a serial number:\n%s", out.String())
	}

	out.Reset()
	if err := run(t.Context(), []string{"-fields", "ac_o_p_total,b_soc_total", "pa030", addr}, &out, io.Discard); err != nil {
		t.Fatalf("run(-fields) error = %v", err)
	}
	if want := "ac_o_p_total: 527 W\nb_soc_total: 81 %\n"; out.String() != want {
		t.Errorf("run(-fields ac_o_p_total,b_soc_total) = %q, want %q", out.String(), want)
	}
}

// Invalid arguments fail before any connection: the host is unroutable, so a
// connection attempt would hang until the timeout instead.
func TestRunUsage(t *testing.T) {
	for _, args := range []string{
		"",
		"el300 192.0.2.1",
		"pa030",
		"pa030 192.0.2.1 extra",
		"models extra",
		"-pack 0 balco260 192.0.2.1",
		"-pack 2 -fields b_soc balco260 192.0.2.1",
		"-timeout 0s pa030 192.0.2.1",
	} {
		start := time.Now()
		err := run(t.Context(), strings.Fields(args), io.Discard, io.Discard)
		if err == nil || !strings.HasPrefix(err.Error(), "usage:") {
			t.Errorf("run(%q) error = %v, want the usage", args, err)
		}
		if time.Since(start) > time.Second {
			t.Errorf("run(%q) took %v: it reached the network", args, time.Since(start))
		}
	}
}

func TestRunRefused(t *testing.T) {
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close() // nothing listens there now
	err = run(t.Context(), []string{"pa030", addr}, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "Settings → Modbus TCP") {
		t.Errorf("run(pa030 %s) on a closed port error = %v, want the web page hint", addr, err)
	}
}

func TestRunTimeout(t *testing.T) {
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = ln.Close() }() // accepts and never answers
	start := time.Now()
	err = run(t.Context(), []string{"-timeout", "300ms", "pa030", ln.Addr().String()}, io.Discard, io.Discard)
	if err == nil {
		t.Fatal("run() against a silent station error = nil, want a timeout")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("run(-timeout 300ms) gave up after %v", elapsed)
	}
}
