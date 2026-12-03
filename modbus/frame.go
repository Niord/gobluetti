package modbus

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Modbus TCP as BLUETTI stations serve it: an MBAP header (transaction id,
// protocol id 0, length of the rest, unit id) and function 03, all big-endian.
const (
	readHolding = 0x03
	mbapSize    = 7
)

// errBadResponse marks an answer that does not belong to the request: after
// it the byte stream cannot be trusted.
var errBadResponse = errors.New("modbus: invalid response")

// An ExceptionError is an exception answer: the station understood the request
// and refused it, for example code 2 for an address it does not serve.
type ExceptionError struct {
	Function byte // the function code of the refused request
	Code     byte // the Modbus exception code
}

func (e *ExceptionError) Error() string {
	return fmt.Sprintf("modbus: station refused function %#02x: exception %d", e.Function, e.Code)
}

// appendRequest appends a request to read count holding registers from addr.
func appendRequest(b []byte, tid uint16, unit byte, addr, count uint16) []byte {
	b = binary.BigEndian.AppendUint16(b, tid)
	b = binary.BigEndian.AppendUint16(b, 0) // protocol id
	b = binary.BigEndian.AppendUint16(b, 6) // unit, function, address, count
	b = append(b, unit, readHolding)
	b = binary.BigEndian.AppendUint16(b, addr)
	return binary.BigEndian.AppendUint16(b, count)
}

// readResponse reads the answer to request tid for count registers on unit.
// A Modbus exception is an *ExceptionError; any other mismatch wraps
// errBadResponse.
func readResponse(r io.Reader, tid uint16, unit byte, count uint16) ([]uint16, error) {
	var hdr [mbapSize]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, readError(err)
	}
	gotTID := binary.BigEndian.Uint16(hdr[0:])
	proto := binary.BigEndian.Uint16(hdr[2:])
	length := int(binary.BigEndian.Uint16(hdr[4:]))
	if gotTID != tid || proto != 0 || hdr[6] != unit || length < 3 || length > 254 {
		return nil, fmt.Errorf("%w: header % X answers transaction %d unit %d", errBadResponse, hdr, tid, unit)
	}
	pdu := make([]byte, length-1) // the unit id is counted in length
	if _, err := io.ReadFull(r, pdu); err != nil {
		return nil, readError(err)
	}
	switch {
	case pdu[0] == readHolding|0x80 && length == 3:
		return nil, &ExceptionError{Function: readHolding, Code: pdu[1]}
	case pdu[0] != readHolding:
		return nil, fmt.Errorf("%w: function %#02x, want %#02x", errBadResponse, pdu[0], readHolding)
	case int(pdu[1]) != 2*int(count) || len(pdu) != 2+2*int(count):
		return nil, fmt.Errorf("%w: %d data bytes, want %d", errBadResponse, len(pdu)-2, 2*count)
	}
	regs := make([]uint16, count)
	for i := range regs {
		regs[i] = binary.BigEndian.Uint16(pdu[2+2*i:])
	}
	return regs, nil
}

// readError classifies a failed read: a stream that ended mid-answer is an
// invalid response; anything else (a timeout, a reset) is returned as is.
func readError(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("%w: answer cut short: %w", errBadResponse, err)
	}
	return err
}
