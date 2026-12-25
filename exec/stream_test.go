package exec

import (
	"errors"
	"sync"
	"testing"

	"github.com/opencharly/spec/callerror"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// A frame is read back as it was sent, and what is no #Stream message of the call is `invalid` (D-PROTO-6).
func TestReadStreamFrame(t *testing.T) {
	sent := spec.StreamWire{Chunk: &spec.StreamChunk{Stream: "stdout", Data: "aGk="}, CallID: testCall}
	frame, err := StreamFrame(sent)
	if err != nil {
		t.Fatal(err)
	}
	if frame.GetCallId() != testCall || string(frame.GetStreamJson()) != `{"chunk":{"stream":"stdout","data":"aGk="}}` {
		t.Errorf("the frame is %v", frame)
	}
	got, err := ReadStreamFrame(frame, testCall)
	if err != nil || got.Chunk == nil || *got.Chunk != *sent.Chunk || got.CallID != testCall {
		t.Errorf("read %+v (%v), want %+v", got, err, sent)
	}

	const exit = `{"exit":{"exit_status":3}}`
	for _, c := range []struct {
		what, id, arm string
		ok            bool
	}{
		{"a frame without an id is of the call of its stream", "", exit, true},
		{"another call", "ffffffffffffffffffffffffffffffff", exit, false},
		{"no arm", testCall, `{}`, false},
		{"null", testCall, `null`, false},
		{"no JSON", testCall, ``, false},
		{"two arms", testCall, `{"exit":{"exit_status":0},"resize":{"height":1,"width":1}}`, false},
		{"an exit without a status", testCall, `{"exit":{}}`, false},
		{"a chunk without data", testCall, `{"chunk":{"stream":"stdout"}}`, false},
		{"text after the message", testCall, exit + exit, false},
		{"an unknown arm", testCall, `{"signal":{}}`, false},
		{"an unknown stream", testCall, `{"chunk":{"stream":"terminal","data":""}}`, false},
		{"another call inside the arm", testCall, `{"exit":{"exit_status":0},"call_id":"ffffffffffffffffffffffffffffffff"}`, false},
		{"one arm twice", testCall, `{"exit":{"exit_status":1},"exit":{"exit_status":0}}`, false},
	} {
		for kind, frame := range map[string]interface {
			GetStreamJson() []byte
			GetCallId() string
		}{
			"TerminalFrame": &pb.TerminalFrame{CallId: c.id, StreamJson: []byte(c.arm)},
			"StreamFrame":   &pb.StreamFrame{CallId: c.id, StreamJson: []byte(c.arm)},
		} {
			_, err := ReadStreamFrame(frame, testCall)
			var said *callerror.Error
			if (err == nil) != c.ok || err != nil && (!errors.As(err, &said) || said.Said.Code != "invalid") {
				t.Errorf("%s in a %s: %v, want accepted=%v", c.what, kind, err, c.ok)
			}
		}
	}
}

// Commands run at the same time, and each reads its own frames (D-PROTO-9).
func TestReadStreamFrameConcurrently(t *testing.T) {
	var wg sync.WaitGroup
	for n := range 16 {
		wg.Go(func() {
			for range 50 {
				frame, err := StreamFrame(spec.StreamWire{Exit: &spec.StreamExit{Exit_status: int64(n)}, CallID: testCall})
				if err != nil {
					t.Error(err)
					return
				}
				if m, err := ReadStreamFrame(frame, testCall); err != nil || m.Exit == nil || m.Exit.Exit_status != int64(n) {
					t.Errorf("read %+v (%v), want the exit status %d", m, err, n)
				}
			}
		})
	}
	wg.Wait()
}
