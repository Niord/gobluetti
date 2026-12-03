package modbus

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"time"
)

// Errors that callers can match with [errors.Is].
var (
	// ErrUnsupportedModel reports a model id that [Models] does not list.
	ErrUnsupportedModel = errors.New("modbus: unsupported model")
	// ErrNotSupported reports a read the model does not support, such as a
	// battery pack on a model whose pack unit ids are not confirmed.
	ErrNotSupported = errors.New("modbus: not supported by this model")
	// ErrNoPack reports a battery pack slot with no reporting pack: it
	// answers with an empty type and 0 V.
	ErrNoPack = errors.New("modbus: no battery pack reporting")
)

var errClosed = errors.New("modbus: connection closed")

const (
	defaultPort    = "502"
	requestTimeout = 5 * time.Second
)

// A Conn is a connection to one station's Modbus TCP server, made by Dial.
// Its methods may be called concurrently; requests go to the station one at
// a time, and a failed request is never retried. After a timeout, an I/O
// error, or an answer that does not fit its request, the Conn is closed:
// every later call fails, and the caller dials again.
type Conn struct {
	model   *model
	address string // host:port, for models that dial per read

	reqMu sync.Mutex // held for a whole read; guards tid
	tid   uint16

	connMu sync.Mutex // guards nc and closed
	nc     net.Conn   // nil between reads on a fresh-connection model
	closed bool
}

// Dial connects to the Modbus TCP server of a station of the given model.
// The address is a host, or host:port; the port defaults to 502. An unknown
// model fails with [ErrUnsupportedModel] before anything is dialed.
func Dial(ctx context.Context, address, model string) (*Conn, error) {
	m := models()[model]
	if m == nil {
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedModel, model)
	}
	address = withPort(address)
	nc, err := dial(ctx, address)
	if err != nil {
		return nil, err
	}
	return &Conn{model: m, address: address, nc: nc}, nil
}

// withPort adds the default port to an address that has none.
func withPort(address string) string {
	if _, _, err := net.SplitHostPort(address); err == nil {
		return address
	}
	return net.JoinHostPort(strings.Trim(address, "[]"), defaultPort)
}

func dial(ctx context.Context, address string) (net.Conn, error) {
	var d net.Dialer
	nc, err := d.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("modbus: connect to %s: %w", address, err)
	}
	return nc, nil
}

// Read reads the named fields of the station, or every field of its model
// when no name is given, and returns them in address order. A name the
// model's map does not have fails the read before anything is sent.
//
// Only the requests that the named fields need are sent: polling a few
// fields often is cheap, while a full read takes up to about 70 requests.
// A field that a firmware does not serve and that the package marks optional
// is left out of the result, and so is a field that carries no value (a
// Balco pack current that reads 0).
func (c *Conn) Read(ctx context.Context, fields ...string) ([]Reading, error) {
	want := make(map[string]bool, len(fields))
	for _, name := range fields {
		if c.model.byName[name] == nil {
			return nil, fmt.Errorf("modbus: model %s has no field %q", c.model.id, name)
		}
		want[name] = true
	}
	var plan []request
	for _, r := range c.model.plan {
		if len(want) == 0 || slices.ContainsFunc(r.fields, func(f *field) bool { return want[f.Name] }) {
			plan = append(plan, r)
		}
	}
	return c.run(ctx, 1, plan, want)
}

// Pack reads battery pack n: on the Balco 260 and Balco 500 packs 2 to 6
// (pack 1 is part of [Conn.Read]), on the FridgePower packs 1 to 6. Each
// pack answers at its own Modbus unit id. Other models and pack numbers fail
// with [ErrNotSupported] before anything is sent, because a request to an
// unexpected unit id stops Modbus TCP on some models until a restart. A slot
// with no reporting pack fails with [ErrNoPack].
func (c *Conn) Pack(ctx context.Context, n int) ([]Reading, error) {
	unit, ok := packUnit(c.model.id, n)
	if !ok {
		return nil, fmt.Errorf("%w: battery pack %d on %s", ErrNotSupported, n, c.model.id)
	}
	rs, err := c.run(ctx, unit, c.model.packPlan, nil)
	if err != nil {
		return nil, err
	}
	var typ string
	var volts float64
	for _, r := range rs {
		switch r.Name {
		case "b_type":
			typ = r.Text
		case "b_v":
			volts = r.Value
		}
	}
	if typ == "" && volts == 0 {
		return nil, fmt.Errorf("%w: battery pack %d", ErrNoPack, n)
	}
	return rs, nil
}

// Close closes the connection. A read in progress fails.
func (c *Conn) Close() error {
	c.connMu.Lock()
	defer c.connMu.Unlock()
	c.closed = true
	if c.nc == nil {
		return nil
	}
	err := c.nc.Close()
	c.nc = nil
	return err
}

// run sends plan to unit and decodes the fields in want, or every field
// when want is empty.
func (c *Conn) run(ctx context.Context, unit byte, plan []request, want map[string]bool) ([]Reading, error) {
	c.reqMu.Lock()
	defer c.reqMu.Unlock()
	nc, err := c.conn(ctx)
	if err != nil {
		return nil, err
	}
	var rs []Reading
	for _, req := range plan {
		regs, err := c.request(ctx, nc, unit, req)
		if exc, ok := errors.AsType[*ExceptionError](err); ok {
			if req.optional && exc.Code == 2 {
				continue
			}
			return nil, fmt.Errorf("modbus: read registers %d-%d: %w", req.addr, req.end(), err)
		}
		if err != nil {
			c.fail(nc)
			return nil, fmt.Errorf("modbus: read registers %d-%d: %w", req.addr, req.end(), err)
		}
		for _, f := range req.fields {
			if len(want) > 0 && !want[f.Name] {
				continue
			}
			if r, ok := f.decode(regs[f.Address-req.addr : f.Address-req.addr+f.count]); ok {
				rs = append(rs, r)
			}
		}
	}
	if c.model.freshConn {
		c.release(nc)
	}
	return rs, nil
}

// conn returns the open connection, dialing a new one on a fresh-connection
// model between reads.
func (c *Conn) conn(ctx context.Context) (net.Conn, error) {
	c.connMu.Lock()
	defer c.connMu.Unlock()
	if c.closed {
		return nil, errClosed
	}
	if c.nc == nil {
		nc, err := dial(ctx, c.address)
		if err != nil {
			return nil, err
		}
		c.nc = nc
	}
	return c.nc, nil
}

// release closes nc after a read on a fresh-connection model; the Conn
// stays usable.
func (c *Conn) release(nc net.Conn) {
	c.connMu.Lock()
	defer c.connMu.Unlock()
	if c.nc == nc {
		_ = c.nc.Close() // the read is complete; nothing is left to report
		c.nc = nil
	}
}

// fail closes the Conn after a request left the byte stream untrusted.
func (c *Conn) fail(nc net.Conn) {
	c.connMu.Lock()
	defer c.connMu.Unlock()
	c.closed = true
	_ = nc.Close() // the request already failed; that error is the one reported
	if c.nc == nc {
		c.nc = nil
	}
}

// request sends one read and waits for its answer, at most requestTimeout
// and never past the context.
func (c *Conn) request(ctx context.Context, nc net.Conn, unit byte, req request) ([]uint16, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.tid++
	deadline := time.Now().Add(requestTimeout)
	d, ok := ctx.Deadline()
	ctxDeadline := ok && d.Before(deadline)
	if ctxDeadline {
		deadline = d
	}
	if err := nc.SetDeadline(deadline); err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() {
		_ = nc.SetDeadline(time.Now()) // wakes the blocked read; the context error is reported
	})
	defer stop()

	frame := appendRequest(nil, c.tid, unit, uint16(req.addr), uint16(req.count)) //nolint:gosec // G115: map addresses and counts are below 65536
	if _, err := nc.Write(frame); err != nil {
		return nil, ctxOr(ctx, ctxDeadline, err)
	}
	regs, err := readResponse(nc, c.tid, unit, uint16(req.count)) //nolint:gosec // G115: counts are at most 50
	if err != nil {
		return nil, ctxOr(ctx, ctxDeadline, err)
	}
	return regs, nil
}

// ctxOr returns the context's error when the context ended the request, and
// a timeout as such otherwise. ctxDeadline reports that the request's
// deadline was the context's, which can pass before ctx.Err reports it.
func ctxOr(ctx context.Context, ctxDeadline bool, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if netErr, ok := errors.AsType[net.Error](err); ok && netErr.Timeout() {
		if ctxDeadline {
			return context.DeadlineExceeded
		}
		return fmt.Errorf("no answer within %v: %w", requestTimeout, err)
	}
	return err
}
