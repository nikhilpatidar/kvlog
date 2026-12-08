package wal

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"time"
)

type RecordType byte

const (
	TypePut    RecordType = 1
	TypeDelete RecordType = 2
	TypeExpire RecordType = 3
)

var (
	ErrIncomplete = errors.New("incomplete WAL record")
	ErrCorrupt    = errors.New("corrupt WAL record")
)

type Record struct {
	Type       RecordType
	Key, Value []byte
	TTL        time.Duration
	CreatedAt  int64
}

const headerSize = 4 + 1 + 4 + 4 + 8 + 8

var table = crc32.MakeTable(crc32.Castagnoli)

func AppendRecord(dst []byte, r Record) ([]byte, error) {
	if r.Type < TypePut || r.Type > TypeExpire || uint64(len(r.Key)) > uint64(^uint32(0)) || uint64(len(r.Value)) > uint64(^uint32(0)) {
		return nil, ErrCorrupt
	}
	body := 1 + 4 + 4 + 8 + 8 + len(r.Key) + len(r.Value) + 4
	if body > int(^uint32(0)) {
		return nil, ErrCorrupt
	}
	n := len(dst)
	dst = append(dst, make([]byte, 4+body)...)
	binary.LittleEndian.PutUint32(dst[n:], uint32(body))
	p := dst[n+4:]
	p[0] = byte(r.Type)
	binary.LittleEndian.PutUint32(p[1:], uint32(len(r.Key)))
	binary.LittleEndian.PutUint32(p[5:], uint32(len(r.Value)))
	binary.LittleEndian.PutUint64(p[9:], uint64(r.TTL))
	binary.LittleEndian.PutUint64(p[17:], uint64(r.CreatedAt))
	copy(p[25:], r.Key)
	copy(p[25+len(r.Key):], r.Value)
	crc := crc32.Checksum(p[:body-4], table)
	binary.LittleEndian.PutUint32(p[body-4:], crc)
	return dst, nil
}
func Decode(buf []byte) (Record, int, error) {
	var r Record
	if len(buf) < 4 {
		return r, 0, ErrIncomplete
	}
	body := int(binary.LittleEndian.Uint32(buf))
	if body < 29 {
		return r, 0, ErrCorrupt
	}
	if body > len(buf)-4 {
		return r, 0, ErrIncomplete
	}
	p := buf[4 : 4+body]
	if p[0] < 1 || p[0] > 3 {
		return r, 0, ErrCorrupt
	}
	kl := uint64(binary.LittleEndian.Uint32(p[1:]))
	vl := uint64(binary.LittleEndian.Uint32(p[5:]))
	if kl+vl+29 != uint64(body) {
		return r, 0, ErrCorrupt
	}
	if crc32.Checksum(p[:body-4], table) != binary.LittleEndian.Uint32(p[body-4:]) {
		return r, 0, ErrCorrupt
	}
	r.Type = RecordType(p[0])
	r.TTL = time.Duration(int64(binary.LittleEndian.Uint64(p[9:])))
	r.CreatedAt = int64(binary.LittleEndian.Uint64(p[17:]))
	r.Key = append([]byte(nil), p[25:25+kl]...)
	r.Value = append([]byte(nil), p[25+kl:25+kl+vl]...)
	return r, 4 + body, nil
}
