package main

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"os"
	"runtime"
	"strconv"
	"testing"
	"time"
)

type contract struct {
	Valid []struct {
		Name    string            `json:"name"`
		Payload string            `json:"payload"`
		Fields  map[string]string `json:"fields"`
	} `json:"valid"`
	Invalid []struct {
		Name    string `json:"name"`
		Payload string `json:"payload"`
	} `json:"invalid"`
}

func load(t *testing.T) (c contract) {
	t.Helper()
	raw, err := os.ReadFile("testdata/contract.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Valid) == 0 || len(c.Invalid) == 0 {
		t.Fatal("empty contract")
	}
	return c
}

func b64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestWritesTheSameStreamFieldsAsPython(t *testing.T) {
	for _, v := range load(t).Valid {
		t.Run(v.Name, func(t *testing.T) {
			f, err := decodeFrame(b64(t, v.Payload))
			if err != nil {
				t.Fatal(err)
			}
			vals := f.streamValues()
			if len(vals) != 2*len(v.Fields) {
				t.Fatalf("got %d fields, want %d", len(vals)/2, len(v.Fields))
			}
			for i := 0; i < len(vals); i += 2 {
				key, want := vals[i].(string), v.Fields[vals[i].(string)]
				switch key {
				case "image":
					if string(vals[i+1].([]byte)) != string(b64(t, want)) {
						t.Error("image bytes differ")
					}
				case "captured_at": // same number, the spelling may differ (1e+16 or 10000000000000000)
					a, _ := strconv.ParseFloat(vals[i+1].(string), 64)
					b, _ := strconv.ParseFloat(want, 64)
					if a != b {
						t.Errorf("captured_at %v, want %v", a, b)
					}
				case "meta":
					var a, b any
					if json.Unmarshal([]byte(vals[i+1].(string)), &a) != nil || json.Unmarshal([]byte(want), &b) != nil {
						t.Fatal("meta is not JSON")
					}
					x, _ := json.Marshal(a)
					y, _ := json.Marshal(b)
					if string(x) != string(y) {
						t.Errorf("meta %s, want %s", x, y)
					}
				default:
					if vals[i+1].(string) != want {
						t.Errorf("%s = %q, want %q", key, vals[i+1], want)
					}
				}
			}
		})
	}
}

func TestRejectsWhatPythonRejects(t *testing.T) {
	for _, v := range load(t).Invalid {
		if _, err := decodeFrame(b64(t, v.Payload)); !errors.Is(err, errBadMessage) {
			t.Errorf("%s: got %v", v.Name, err)
		}
	}
	if _, err := decodeFrame(make([]byte, maxMessageBytes+1)); !errors.Is(err, errBadMessage) {
		t.Error("oversized message accepted")
	}
}

func FuzzDecodeNeverPanics(f *testing.F) {
	f.Add([]byte("\x00\x00\x00\x02{}"))
	f.Add([]byte("\xff\xff\xff\xff"))
	f.Fuzz(func(t *testing.T, p []byte) { _, _ = decodeFrame(p) })
}

type message struct {
	payload []byte
	acks    int
}

func (m *message) Duplicate() bool   { return false }
func (m *message) Qos() byte         { return 1 }
func (m *message) Retained() bool    { return false }
func (m *message) Topic() string     { return "factory/line1/M1/frames" }
func (m *message) MessageID() uint16 { return 1 }
func (m *message) Payload() []byte   { return m.payload }
func (m *message) Ack()              { m.acks++ }

func validPayload() []byte {
	h := []byte(`{"frame_id":"f","machine":"M1","part_type":"p","captured_at":1.5,"meta":{}}`)
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(len(h))), h...), "img"...)
}

func TestRetriesUntilRedisIsBackAndAcksOnce(t *testing.T) {
	calls := 0
	m := &message{payload: validPayload()}
	b := &bridge{ctx: context.Background(), retryDelay: time.Millisecond, store: func(context.Context, frame) error {
		if calls++; calls < 4 {
			if m.acks != 0 {
				t.Error("acknowledged before it was stored")
			}
			return errors.New("redis down")
		}
		return nil
	}}
	b.onMessage(nil, m)
	if calls != 4 || m.acks != 1 || b.forwarded.Load() != 1 {
		t.Fatalf("calls=%d acks=%d forwarded=%d", calls, m.acks, b.forwarded.Load())
	}
}

func TestShutdownDuringAnOutageLeavesTheFrameUnacknowledged(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	m := &message{payload: validPayload()}
	b := &bridge{ctx: ctx, retryDelay: time.Hour, store: func(context.Context, frame) error { cancel(); return errors.New("down") }}
	b.onMessage(nil, m)
	if m.acks != 0 || b.forwarded.Load() != 0 {
		t.Fatal("frame acknowledged although it was never stored")
	}
}

func TestMalformedMessagesAreDroppedAndCounted(t *testing.T) {
	m := &message{payload: []byte("junk")}
	b := &bridge{ctx: context.Background(), store: func(context.Context, frame) error { t.Error("stored junk"); return nil }}
	b.onMessage(nil, m)
	if m.acks != 1 || b.rejected.Load() != 1 {
		t.Fatal("malformed message not dropped")
	}
}

func TestReadyPortSurvivesGarbageCollection(t *testing.T) {
	const addr = "127.0.0.1:19109"
	if err := openReadyPort(addr); err != nil {
		t.Fatal(err)
	}
	for range 5 { // finalizers run in their own goroutine after a collection
		runtime.GC()
		time.Sleep(20 * time.Millisecond)
	}
	c, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatalf("the readiness port closed: %v", err)
	}
	c.Close()
}
