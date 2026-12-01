package history

import (
	"encoding/binary"
	"math"
)

const (
	wireVarint  = 0
	wireFixed64 = 1
	wireBytes   = 2
	wireFixed32 = 5
	wireBits    = 3
	wireMask    = 1<<wireBits - 1
	fixed64Size = 8
	fixed32Size = 4
)

type field struct {
	number uint64
	bytes  []byte
}

type message map[uint64]field

func (m message) number(n uint64) uint64 { return m[n].number }

func (m message) signed(n uint64) (int64, error) {
	v := m[n].number
	if v > math.MaxInt64 {
		return 0, errFormat
	}
	return int64(v), nil
}

func (m message) bytes(n uint64) []byte { return m[n].bytes }

func decode(b []byte) (message, error) {
	out := message{}
	for len(b) > 0 {
		tag, rest, err := varint(b)
		if err != nil || tag>>wireBits == 0 {
			return nil, errFormat
		}
		f, rest, err := decodeField(tag&wireMask, rest)
		if err != nil {
			return nil, err
		}
		if _, seen := out[tag>>wireBits]; !seen {
			out[tag>>wireBits] = f
		}
		b = rest
	}
	return out, nil
}

func decodeField(wire uint64, b []byte) (field, []byte, error) {
	switch wire {
	case wireVarint:
		v, rest, err := varint(b)
		return field{number: v}, rest, err
	case wireFixed64:
		_, rest, err := take(b, fixed64Size)
		return field{}, rest, err
	case wireFixed32:
		_, rest, err := take(b, fixed32Size)
		return field{}, rest, err
	case wireBytes:
		size, rest, err := varint(b)
		if err != nil {
			return field{}, nil, err
		}
		data, rest, err := take(rest, size)
		return field{bytes: data}, rest, err
	}
	return field{}, nil, errFormat
}

func packed(b []byte) ([]uint64, error) {
	var out []uint64
	for len(b) > 0 {
		v, rest, err := varint(b)
		if err != nil {
			return nil, err
		}
		out, b = append(out, v), rest
	}
	return out, nil
}

func varint(b []byte) (uint64, []byte, error) {
	v, n := binary.Uvarint(b)
	if n <= 0 {
		return 0, nil, errFormat
	}
	return v, b[n:], nil
}

func take(b []byte, size uint64) (taken, rest []byte, err error) {
	if size > uint64(len(b)) {
		return nil, nil, errFormat
	}
	return b[:size], b[size:], nil
}
