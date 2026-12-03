package modbus

import (
	"bytes"
	"errors"
	"slices"
	"testing"
)

func TestAppendRequest(t *testing.T) {
	got := appendRequest(nil, 1, 1, 50200, 6)
	want := []byte{0x00, 0x01, 0x00, 0x00, 0x00, 0x06, 0x01, 0x03, 0xC4, 0x18, 0x00, 0x06}
	if !bytes.Equal(got, want) {
		t.Errorf("appendRequest(tid 1, unit 1, 50200, 6) = % X, want % X", got, want)
	}
}

func TestReadResponse(t *testing.T) {
	// Each answer is to request tid 7, unit 1, 2 registers.
	tests := []struct {
		name    string
		answer  []byte
		want    []uint16
		wantErr error // matched with errors.Is; nil means success
		wantExc byte  // when non-zero, the error is an *ExceptionError with this code
	}{
		{
			name:   "two registers",
			answer: []byte{0, 7, 0, 0, 0, 7, 1, 3, 4, 0x02, 0x0F, 0xFF, 0x9C},
			want:   []uint16{527, 0xFF9C},
		},
		{
			name:    "exception",
			answer:  []byte{0, 7, 0, 0, 0, 3, 1, 0x83, 2},
			wantExc: 2,
		},
		{
			name:    "wrong transaction id",
			answer:  []byte{0, 6, 0, 0, 0, 7, 1, 3, 4, 0, 1, 0, 2},
			wantErr: errBadResponse,
		},
		{
			name:    "wrong protocol id",
			answer:  []byte{0, 7, 0, 1, 0, 7, 1, 3, 4, 0, 1, 0, 2},
			wantErr: errBadResponse,
		},
		{
			name:    "wrong unit",
			answer:  []byte{0, 7, 0, 0, 0, 7, 2, 3, 4, 0, 1, 0, 2},
			wantErr: errBadResponse,
		},
		{
			name:    "wrong function",
			answer:  []byte{0, 7, 0, 0, 0, 7, 1, 4, 4, 0, 1, 0, 2},
			wantErr: errBadResponse,
		},
		{
			name:    "byte count for one register",
			answer:  []byte{0, 7, 0, 0, 0, 5, 1, 3, 2, 0, 1},
			wantErr: errBadResponse,
		},
		{
			name:    "length disagrees with byte count",
			answer:  []byte{0, 7, 0, 0, 0, 9, 1, 3, 4, 0, 1, 0, 2, 0, 0},
			wantErr: errBadResponse,
		},
		{
			name:    "cut short",
			answer:  []byte{0, 7, 0, 0, 0, 7, 1, 3, 4, 0, 1},
			wantErr: errBadResponse,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := readResponse(bytes.NewReader(tt.answer), 7, 1, 2)
			if tt.wantExc != 0 {
				mErr, ok := errors.AsType[*ExceptionError](err)
				if !ok || mErr.Code != tt.wantExc || mErr.Function != readHolding {
					t.Errorf("readResponse(% X) error = %v, want *ExceptionError code %d", tt.answer, err, tt.wantExc)
				}
				return
			}
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("readResponse(% X) error = %v, want %v", tt.answer, err, tt.wantErr)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("readResponse(% X) = %v, want %v", tt.answer, got, tt.want)
			}
		})
	}
}
