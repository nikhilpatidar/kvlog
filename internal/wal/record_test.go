package wal

import (
	"errors"
	"testing"
	"time"
)

func TestDecodeMalformedRecords(t *testing.T) {
	base, err := AppendRecord(nil, Record{Type: TypePut, Key: []byte("key"), Value: []byte("value"), TTL: time.Second, CreatedAt: 7})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		mutate func([]byte)
		want   error
	}{
		{"truncated header", func(b []byte) { b = b[:2] }, ErrIncomplete},
		{"truncated body", func(b []byte) {}, ErrIncomplete},
		{"checksum mismatch", func(b []byte) { b[len(b)-1] ^= 1 }, ErrCorrupt},
		{"unknown type", func(b []byte) { b[4] = 9 }, ErrCorrupt},
		{"length disagreement", func(b []byte) { b[5]++ }, ErrCorrupt},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := append([]byte(nil), base...)
			if tt.name == "truncated header" {
				b = b[:2]
			} else if tt.name == "truncated body" {
				b = b[:len(b)-1]
			} else {
				tt.mutate(b)
			}
			_, _, got := Decode(b)
			if !errors.Is(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestZeroLengthKeyAndValue(t *testing.T) {
	b, err := AppendRecord(nil, Record{Type: TypePut})
	if err != nil {
		t.Fatal(err)
	}
	r, n, err := Decode(b)
	if err != nil || n != len(b) || len(r.Key) != 0 || len(r.Value) != 0 {
		t.Fatalf("record=%#v n=%d err=%v", r, n, err)
	}
}

func TestDecodeLengthTooSmall(t *testing.T) {
	b := []byte{1, 0, 0, 0, 1}
	if _, _, err := Decode(b); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("got %v", err)
	}
}

func FuzzDecode(f *testing.F) {
	b, _ := AppendRecord(nil, Record{Type: TypePut, Key: []byte("seed")})
	f.Add(b)
	f.Fuzz(func(t *testing.T, b []byte) { _, _, _ = Decode(b) })
}
