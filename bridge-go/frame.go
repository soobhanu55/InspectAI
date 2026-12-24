package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

// The wire format is defined by backend/streaming/mqtt.py: a 4-byte big-endian header length, a JSON header, then the
// raw image bytes. testdata/contract.json is written by the Python code and read by the tests on both sides.

const maxMessageBytes = 8 * 1024 * 1024

var errBadMessage = errors.New("bad message")

type frame struct {
	ID, Machine, PartType string
	CapturedAt            float64
	Meta                  string // JSON object, forwarded without interpreting it
	Image                 []byte
}

func bad(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{errBadMessage}, a...)...)
}

func decodeFrame(p []byte) (frame, error) {
	if len(p) > maxMessageBytes {
		return frame{}, bad("message too large")
	}
	if len(p) < 4 {
		return frame{}, bad("message shorter than its length prefix")
	}
	n := uint64(binary.BigEndian.Uint32(p))
	if n == 0 || 4+n > uint64(len(p)) {
		return frame{}, bad("header length does not fit the message")
	}
	var h struct {
		ID         *string         `json:"frame_id"`
		Machine    *string         `json:"machine"`
		PartType   *string         `json:"part_type"`
		CapturedAt *float64        `json:"captured_at"`
		Meta       json.RawMessage `json:"meta"`
	}
	if err := json.Unmarshal(p[4:4+n], &h); err != nil {
		return frame{}, bad("bad header: %v", err)
	}
	if h.ID == nil || h.Machine == nil || h.PartType == nil || h.CapturedAt == nil {
		return frame{}, bad("bad header: missing field")
	}
	meta := []byte("{}")
	if h.Meta != nil {
		if meta = bytes.TrimSpace(h.Meta); meta[0] != '{' {
			return frame{}, bad("bad header: meta is not an object")
		}
	}
	return frame{*h.ID, *h.Machine, *h.PartType, *h.CapturedAt, string(meta), p[4+n:]}, nil
}

// streamValues are the fields RedisStreamBroker._decode in backend/streaming/broker.py reads.
func (f frame) streamValues() []any {
	return []any{"frame_id", f.ID, "machine", f.Machine, "part_type", f.PartType,
		"captured_at", strconv.FormatFloat(f.CapturedAt, 'f', -1, 64), "meta", f.Meta, "image", f.Image}
}
