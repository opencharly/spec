package exec_test

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/grpc"

	"github.com/opencharly/spec/exec"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// answering is a host that gives this answer to every call.
type answering struct {
	pb.CharlyClient
	answer string
}

func (h answering) Get(context.Context, *pb.GetInput, ...grpc.CallOption) (*pb.GetOutput, error) {
	return &pb.GetOutput{Get: []byte(h.answer)}, nil
}

func (h answering) Put(context.Context, *pb.PutInput, ...grpc.CallOption) (*pb.PutOutput, error) {
	return &pb.PutOutput{Put: []byte(h.answer)}, nil
}

func (h answering) List(context.Context, *pb.ListInput, ...grpc.CallOption) (*pb.ListOutput, error) {
	return &pb.ListOutput{List: []byte(h.answer)}, nil
}

func (h answering) Forward(context.Context, *pb.ForwardInput, ...grpc.CallOption) (*pb.ForwardOutput, error) {
	return &pb.ForwardOutput{Forward: []byte(h.answer)}, nil
}

// TestAnAnswerIsHeldToItsDefinition: what the host answers is refused when it is no message of its definition, or the
// value of another store than the one asked for (D-PROTO-6).
func TestAnAnswerIsHeldToItsDefinition(t *testing.T) {
	get := func(e *exec.Executor) error {
		_, err := e.Get(t.Context(), spec.StoreKeyWire{PluginPackage: &struct{}{}})
		return err
	}
	secret := func(e *exec.Executor) error {
		_, err := e.Get(t.Context(), spec.StoreKeyWire{Secret: "db"})
		return err
	}
	put := func(e *exec.Executor) error { _, err := e.Put(t.Context(), spec.PutInputWire{}); return err }
	list := func(e *exec.Executor) error {
		_, err := e.List(t.Context(), spec.ListInput{Store: "record"})
		return err
	}
	forward := func(e *exec.Executor) error { _, err := e.Forward(t.Context(), "", 80); return err }
	digest := `{"digest":"sha256:` + strings.Repeat("a", 64) + `"}`
	for _, c := range []struct {
		name         string
		call         func(*exec.Executor) error
		answer, want string
	}{
		{"get", get, `{"plugin_package":{}}`, ""},
		{"get", get, `{}`, "#StoreValue: it has no `plugin_package`, which was asked for"},
		{"get", get, `{"state":{}}`, "#StoreValue: it has no `plugin_package`, which was asked for"},
		{"get secret", secret, `{"secret":""}`, ""},
		{"get secret", secret, `{}`, "#StoreValue: it has no `secret`, which was asked for"},
		{"get", get, `[]`, "#StoreValue: "},
		{"get", get, `{"plugin_package":null}`, "#StoreValue: "},
		{"get", get, `{"plugin_package":{},"state":{}}`, "#StoreValue: "},
		{"get", get, `{"plugin_package":{"opencharly/plugin-a":{}}}`, "#StoreValue: "},
		{"put", put, digest, ""},
		{"put", put, `{}`, "#PutOutput: "},
		{"list", list, `{"name":["one"]}`, ""},
		{"list", list, `{"name":["one","one"]}`, "#NameList: "},
		{"forward", forward, `{"address":"127.0.0.1:80"}`, ""},
		{"forward", forward, `{}`, "#ForwardOutput: "},
	} {
		err := c.call(exec.NewInProcExecutor(answering{answer: c.answer}, "web"))
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s %s: %v", c.name, c.answer, err)
		case c.want != "" && (err == nil || !strings.HasPrefix(err.Error(), "invalid: the answer of the host: "+c.want)):
			t.Errorf("%s %s: %v, want %s", c.name, c.answer, err, c.want)
		}
	}
}
