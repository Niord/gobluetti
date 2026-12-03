package modbus

import (
	"encoding/binary"
	"errors"
	"io"
	"maps"
	"net"
	"sync"
	"testing"
)

// A seenFrame is one request the fake station received.
type seenFrame struct {
	unit, function byte
	addr, count    uint16
}

// A fakeStation is a Modbus TCP server over a register image. A request that
// touches a register outside the image gets exception 2, so a test sees any
// read of an address the map does not declare.
type fakeStation struct {
	mu      sync.Mutex
	regs    map[byte]map[uint16]uint16 // unit id → register → value
	exc     map[uint16]byte            // request start address → exception code
	frames  []seenFrame
	accepts int
	closed  chan struct{} // one signal per connection the client closed
}

func newFakeStation(regs map[byte]map[uint16]uint16) *fakeStation {
	return &fakeStation{regs: regs, exc: map[uint16]byte{}, closed: make(chan struct{}, 16)}
}

// listen serves s on a loopback port until the test ends and returns the
// address.
func (s *fakeStation) listen(t *testing.T) string {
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
			s.mu.Lock()
			s.accepts++
			s.mu.Unlock()
			wg.Go(func() { s.serve(nc) })
		}
	})
	return ln.Addr().String()
}

// serve answers requests on nc until the client closes it.
func (s *fakeStation) serve(nc net.Conn) {
	defer func() { _ = nc.Close() }() // the client went away; nothing to report
	var req [12]byte
	for {
		if _, err := io.ReadFull(nc, req[:]); err != nil {
			if errors.Is(err, io.EOF) {
				s.closed <- struct{}{}
			}
			return
		}
		f := seenFrame{
			unit:     req[6],
			function: req[7],
			addr:     binary.BigEndian.Uint16(req[8:]),
			count:    binary.BigEndian.Uint16(req[10:]),
		}
		s.mu.Lock()
		s.frames = append(s.frames, f)
		answer := s.answer(req[:2], f)
		s.mu.Unlock()
		if _, err := nc.Write(answer); err != nil {
			return
		}
	}
}

func (s *fakeStation) answer(tid []byte, f seenFrame) []byte {
	exception := func(code byte) []byte {
		return append(tid, 0, 0, 0, 3, f.unit, f.function|0x80, code)
	}
	if code, ok := s.exc[f.addr]; ok {
		return exception(code)
	}
	image := s.regs[f.unit]
	data := make([]byte, 0, 2*f.count)
	for a := range f.count {
		v, ok := image[f.addr+a]
		if !ok {
			return exception(2)
		}
		data = binary.BigEndian.AppendUint16(data, v)
	}
	b := append(tid, 0, 0)
	b = binary.BigEndian.AppendUint16(b, uint16(3+len(data))) //nolint:gosec // G115: at most 50 registers
	b = append(b, f.unit, f.function, byte(len(data)))        //nolint:gosec // G115: at most 100 bytes
	return append(b, data...)
}

func (s *fakeStation) seen() []seenFrame {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]seenFrame(nil), s.frames...)
}

// imageOf is a register image with every register of the model's fields at
// zero, then the given values.
func imageOf(t *testing.T, model string, values map[uint16]uint16) map[uint16]uint16 {
	t.Helper()
	m := models()[model]
	if m == nil {
		t.Fatalf("no model %q", model)
	}
	img := map[uint16]uint16{}
	for _, f := range m.fields {
		for a := range f.count {
			img[uint16(f.Address+a)] = 0 //nolint:gosec // G115: map addresses are below 65536
		}
	}
	maps.Copy(img, values)
	return img
}

// probePA030 holds registers read from a real Apex 300 on 2026-12-03 (IoT
// 8026.17), serial number left out.
var probePA030 = map[uint16]uint16{
	50002: 527,
	50012: 0x15C4, 50013: 0,
	50016: 0x182B, 50017: 0,
	50200: 0x5041, 50201: 0x3033, 50202: 0x0030,
	50210: 0x5D01, 50211: 0x0003,
	50212: 0x514A, 50213: 0x0003,
	51002: 5300, 51003: 71, 51004: 81, 51005: 96, 51006: 2, 51007: 1770,
}
