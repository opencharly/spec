package exec

import (
	"context"
	"encoding/json"
	"testing"

	"google.golang.org/grpc"

	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/climodel"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// forwardClient answers `forward` with a fixed reply and keeps the request.
type forwardClient struct {
	pb.CharlyClient
	reply *pb.ForwardOutput
	err   error
	got   *pb.ForwardInput
}

func (c *forwardClient) Forward(_ context.Context, in *pb.ForwardInput, _ ...grpc.CallOption) (*pb.ForwardOutput, error) {
	c.got = in
	return c.reply, c.err
}

func TestForwardSendsAValidRequestAndReadsTheAddress(t *testing.T) {
	c := &forwardClient{reply: &pb.ForwardOutput{Forward: []byte(`{"address":"127.0.0.1:41235"}`)}}
	for _, tt := range []struct {
		identity string
		host     spec.Hostname
		want     string
	}{
		{"", "", `{"host":"127.0.0.1","port":8443}`},
		{"pod.web", "10.0.0.4", `{"identity":"pod.web","host":"10.0.0.4","port":8443}`},
	} {
		got, err := NewInProcExecutor(c, tt.identity).Forward(t.Context(), tt.host, 8443)
		if err != nil || got != "127.0.0.1:41235" {
			t.Errorf("Forward = %q, %v", got, err)
		}
		if in := string(c.got.GetForward()); in != tt.want {
			t.Errorf("sent %s, want %s", in, tt.want)
		}
		var in spec.ForwardInput
		if err := json.Unmarshal(c.got.GetForward(), &in); err != nil {
			t.Fatal(err)
		}
		if err := climodel.ValidateGenerated("#ForwardInput", in); err != nil {
			t.Errorf("the request is no #ForwardInput: %v", err)
		}
	}
	c.reply, c.err = nil, callerror.Errorf("denied", "no check")
	if got, err := NewInProcExecutor(c, "").Forward(t.Context(), "", 1); err == nil || err.Error() != "denied: no check" {
		t.Errorf("a refusal was read as the address %q and %v", got, err)
	}
}

// A check has no identity to name, and an empty one is no #Ref.
func TestExecWithoutAnIdentityNamesNone(t *testing.T) {
	c := &venueClient{venue: []*pb.TerminalFrame{{StreamJson: []byte(`{"exit":{"exit_status":0}}`)}}}
	if _, _, _, err := NewInProcExecutor(c, "").RunCapture(t.Context(), "true"); err != nil {
		t.Fatal(err)
	}
	if got, want := string(c.sent[0].GetInputJson()), `{"command":["sh","-c","true"]}`; got != want {
		t.Errorf("sent %s, want %s", got, want)
	}
}

func TestRunCaptureAsNamesTheUser(t *testing.T) {
	c := &venueClient{venue: []*pb.TerminalFrame{{StreamJson: []byte(`{"exit":{"exit_status":0}}`)}}}
	if _, _, _, err := NewInProcExecutor(c, "").RunCaptureAs(t.Context(), "id -un", "arch"); err != nil {
		t.Fatal(err)
	}
	if got, want := string(c.sent[0].GetInputJson()), `{"command":["sh","-c","id -un"],"run_as":"arch"}`; got != want {
		t.Errorf("sent %s, want %s", got, want)
	}
}
