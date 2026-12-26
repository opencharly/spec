package exec

import (
	"context"
	"encoding/json"
	"testing"

	pb "github.com/opencharly/spec/proto"
)

// The first exec frame carries the served call's header and call_id when the caller threaded one
// (D-PROTO-12), and carries none when it did not — a sender never mints a call id.
func TestExecCarriesTheServedCallHeader(t *testing.T) {
	hdr := CallHeader{CallID: "call-42", Key: "kind:agent", Deadline: "1m", Grace: "10s"}

	t.Run("threaded", func(t *testing.T) {
		c := &venueClient{venue: []*pb.TerminalFrame{exitFrame(0)}}
		ctx := ContextWithCallHeader(context.Background(), hdr)
		if _, _, _, err := NewInProcExecutor(c, "web").RunCapture(ctx, "true"); err != nil {
			t.Fatalf("RunCapture: %v", err)
		}
		if len(c.sent) == 0 {
			t.Fatal("no frame sent")
		}
		f := c.sent[0]
		if f.GetCallId() != "call-42" {
			t.Fatalf("call_id = %q, want call-42", f.GetCallId())
		}
		var got CallHeader
		if err := json.Unmarshal(f.GetHeaderJson(), &got); err != nil {
			t.Fatalf("header_json: %v", err)
		}
		if got != hdr {
			t.Fatalf("header = %+v, want %+v", got, hdr)
		}
	})

	t.Run("absent", func(t *testing.T) {
		c := &venueClient{venue: []*pb.TerminalFrame{exitFrame(0)}}
		if _, _, _, err := NewInProcExecutor(c, "web").RunCapture(context.Background(), "true"); err != nil {
			t.Fatalf("RunCapture: %v", err)
		}
		f := c.sent[0]
		if len(f.GetHeaderJson()) != 0 || f.GetCallId() != "" {
			t.Fatalf("sent header_json=%q call_id=%q without a threaded header", f.GetHeaderJson(), f.GetCallId())
		}
	})
}
