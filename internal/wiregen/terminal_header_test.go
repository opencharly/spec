package main

import (
	"testing"

	pb "github.com/opencharly/spec/proto"
	"google.golang.org/protobuf/proto"
)

// TestTerminalFrameCarriesTheCallHeader pins the wire contract of opencharly/spec#711's
// header share: TerminalFrame has header_json as field 4 (bytes), beside input_json=1,
// stream_json=2 and call_id=3, and a frame built with it survives a marshal/unmarshal round
// trip. It fails if the field is dropped or renumbered.
func TestTerminalFrameCarriesTheCallHeader(t *testing.T) {
	fields := (&pb.TerminalFrame{}).ProtoReflect().Descriptor().Fields()
	fd := fields.ByName("header_json")
	if fd == nil {
		t.Fatal("TerminalFrame has no header_json field")
	}
	if fd.Number() != 4 {
		t.Errorf("header_json number = %d, want 4", fd.Number())
	}
	if fd.Kind().String() != "bytes" {
		t.Errorf("header_json kind = %s, want bytes", fd.Kind())
	}

	header := []byte(`{"call_id":"c1","caller":"plugin-port"}`)
	in := &pb.TerminalFrame{InputJson: []byte(`{"identity":"x"}`), HeaderJson: header}
	b, err := proto.Marshal(in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out pb.TerminalFrame
	if err := proto.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if string(out.GetHeaderJson()) != string(header) {
		t.Errorf("HeaderJson = %q, want %q", out.GetHeaderJson(), header)
	}
	if string(out.GetInputJson()) != string(in.GetInputJson()) {
		t.Errorf("InputJson = %q, want %q", out.GetInputJson(), in.GetInputJson())
	}
}
