package exec

import (
	"context"
	"encoding/json"
	"strings"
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
	c.reply, c.err = nil, callerror.Errorf("invalid", "no check")
	if got, err := NewInProcExecutor(c, "").Forward(t.Context(), "", 1); err == nil || err.Error() != "invalid: no check" {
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

// The user of a command goes to core as the message of the caller has it: an account of the venue, and no name of
// charly (D-NAME-2). Without one the command runs as the deployment's user.
func TestACommandNamesItsUser(t *testing.T) {
	check := spec.CheckInput{Run_as: "_www"}
	for name, c := range map[string]struct {
		call func(*Executor) error
		user any
	}{
		"RunCaptureAs": {func(e *Executor) error {
			_, _, _, err := e.RunCaptureAs(t.Context(), "id -un", check.Run_as)
			return err
		}, "_www"},
		"RunCaptureInput": {func(e *Executor) error {
			_, _, _, err := e.RunCaptureInput(t.Context(), "id -un", check.Run_as, strings.NewReader(""))
			return err
		}, "_www"},
		"RunCapture":      {func(e *Executor) error { _, _, _, err := e.RunCapture(t.Context(), "id -un"); return err }, nil},
		"GetFile as root": {func(e *Executor) error { _, err := e.GetFile(t.Context(), "/etc/x", true); return err }, "root"},
		"GetFile":         {func(e *Executor) error { _, err := e.GetFile(t.Context(), "/etc/x", false); return err }, nil},
	} {
		core := &venueClient{venue: []*pb.TerminalFrame{exitFrame(0)}}
		if err := c.call(NewInProcExecutor(core, "web")); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if got := inputOf(t, core.sent)["run_as"]; got != c.user {
			t.Errorf("%s runs as %v, want %v", name, got, c.user)
		}
	}
}
