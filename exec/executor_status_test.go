package exec_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/status"

	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/exec"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// host answers each row with a reply that also has the field of an existing plugin's error, and with err.
type host struct {
	pb.CharlyClient
	err error
}

var fromAnExistingPlugin = []byte(`{"code":"invalid","message":"from the reply"}`)

func (h host) Forward(context.Context, *pb.ForwardInput, ...grpc.CallOption) (*pb.ForwardOutput, error) {
	return &pb.ForwardOutput{Forward: []byte(`{"address":"127.0.0.1:1"}`), ErrorJson: fromAnExistingPlugin}, h.err
}

func (h host) Get(context.Context, *pb.GetInput, ...grpc.CallOption) (*pb.GetOutput, error) {
	return &pb.GetOutput{Get: []byte(`{"release":"v2026.001.0001"}`), ErrorJson: fromAnExistingPlugin}, h.err
}

func (h host) Put(context.Context, *pb.PutInput, ...grpc.CallOption) (*pb.PutOutput, error) {
	return &pb.PutOutput{Put: []byte(`{"digest":"sha256:` + strings.Repeat("a", 64) + `"}`), ErrorJson: fromAnExistingPlugin}, h.err
}

func (h host) List(context.Context, *pb.ListInput, ...grpc.CallOption) (*pb.ListOutput, error) {
	return &pb.ListOutput{List: []byte(`{"name":["one"]}`), ErrorJson: fromAnExistingPlugin}, h.err
}

func (h host) Delete(context.Context, *pb.DeleteInput, ...grpc.CallOption) (*pb.DeleteOutput, error) {
	return &pb.DeleteOutput{ErrorJson: fromAnExistingPlugin}, h.err
}

func (h host) Exec(context.Context, ...grpc.CallOption) (pb.Charly_ExecClient, error) {
	return &ended{err: h.err}, nil
}

// ended is the stream of a command that ends with err, or with the exit status 0 without one.
type ended struct {
	pb.Charly_ExecClient
	err  error
	exit bool
}

func (*ended) Send(*pb.TerminalFrame) error { return nil }

func (s *ended) Recv() (*pb.TerminalFrame, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.exit {
		return nil, io.EOF
	}
	s.exit = true
	return &pb.TerminalFrame{StreamJson: []byte(`{"exit":{"exit_status":0}}`)}, nil
}

func (h host) Commit(context.Context, *pb.CommitInput, ...grpc.CallOption) (*pb.CommitOutput, error) {
	return &pb.CommitOutput{ErrorJson: fromAnExistingPlugin}, h.err
}

// TestTheStatusAloneSaysThatARequestFailed: core ends a failed request with its status, and a plugin reads the
// error there and nowhere else (D-PROTO-7, D-PLUG-9).
func TestTheStatusAloneSaysThatARequestFailed(t *testing.T) {
	for name, request := range map[string]func(*exec.Executor) error{
		"forward": func(e *exec.Executor) error { _, err := e.Forward(t.Context(), "", 1); return err },
		"get": func(e *exec.Executor) error {
			_, err := e.Get(t.Context(), spec.StoreKeyWire{Release: "example.org/a/b"})
			return err
		},
		"put": func(e *exec.Executor) error { _, err := e.Put(t.Context(), spec.PutInputWire{}); return err },
		"list": func(e *exec.Executor) error {
			_, err := e.List(t.Context(), spec.ListInput{Store: "record"})
			return err
		},
		"delete": func(e *exec.Executor) error { return e.Delete(t.Context(), spec.DeleteInputWire{Record: "one"}) },
		"exec":   func(e *exec.Executor) error { _, _, _, err := e.RunCapture(t.Context(), "true"); return err },
		"commit": func(e *exec.Executor) error { return e.Commit(t.Context(), spec.CommitInput{}) },
	} {
		if err := request(exec.NewInProcExecutor(host{}, "web")); err != nil {
			t.Errorf("%s: a request with the status OK failed: %v", name, err)
		}
		over := status.Convert(callerror.Errorf("unavailable", "from the status")).Err() // as a socket gives it
		failed := host{err: over}
		if err := request(exec.NewInProcExecutor(failed, "web")); err == nil || err.Error() != "unavailable: from the status" {
			t.Errorf("%s: %v, want the error of the status", name, err)
		}
	}
}
