package exec

import (
	"bytes"
	"encoding/json"
	"slices"

	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/climodel"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// StreamFrame is the protocol frame of one #Stream message: the arm in stream_json, the call's id beside it.
func StreamFrame(m spec.StreamWire) (*pb.TerminalFrame, error) {
	id := string(m.CallID)
	m.CallID = ""
	arm, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return &pb.TerminalFrame{StreamJson: arm, CallId: id}, nil
}

// ReadStreamFrame reads the #Stream message of a frame of the call callID and holds it to its definition
// (D-PROTO-6). The first frame of a call names it for the whole stream, so a frame without an id is of that
// call, and a frame of another call is refused.
func ReadStreamFrame(frame interface {
	GetStreamJson() []byte
	GetCallId() string
}, callID spec.CallId) (spec.StreamWire, error) {
	var m spec.StreamWire
	if id := spec.CallId(frame.GetCallId()); id != "" && id != callID {
		return m, callerror.Errorf("invalid", "#Stream.call_id: the frame is of another call")
	}
	arm, ok := bytes.CutPrefix(bytes.TrimSpace(frame.GetStreamJson()), []byte("{"))
	if !ok {
		return m, callerror.Errorf("invalid", "#Stream: stream_json holds no JSON object")
	}
	id, err := json.Marshal(callID)
	if err != nil {
		return m, err
	}
	message := slices.Concat([]byte(`{"call_id":`), id, []byte(","), arm)
	if err := climodel.DecodeReceivedJSON("#Stream", message, &m); err != nil {
		return m, callerror.Errorf("invalid", "%v", err)
	}
	return m, nil
}
