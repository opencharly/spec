package exec_test

import (
	"context"
	"reflect"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/opencharly/spec/exec"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
	"github.com/opencharly/spec/statestore"
)

// hostStore is an in-proc ExecutorServiceClient whose `get` is the host's own serving logic.
type hostStore struct {
	pb.ExecutorServiceClient
	st    *statestore.Store
	scope *statestore.Scope
}

func (h hostStore) Get(_ context.Context, in *pb.StoreGetRequest, _ ...grpc.CallOption) (*pb.StoreGetReply, error) {
	return h.st.ServeGet(h.scope, in)
}

func newHostStore(t *testing.T, scope *statestore.Scope) *exec.Executor {
	t.Helper()
	st, err := statestore.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return exec.NewInProcExecutor(hostStore{st: st, scope: scope})
}

// TestGetReturnsTheCallersOwnConfigSection: a plugin's `get {config: {}}` comes back keyed by the
// config store, carrying the section the host resolved for it (DESIGN §4.6, D-STORE-2).
func TestGetReturnsTheCallersOwnConfigSection(t *testing.T) {
	own := spec.Opaque{"retention": map[string]any{"image": float64(3)}}
	e := newHostStore(t, &statestore.Scope{Config: own})
	v, err := e.Get(context.Background(), spec.StoreKeyWire{Config: &struct{}{}})
	if err != nil {
		t.Fatalf("Get config: %v", err)
	}
	if v.Config == nil || !reflect.DeepEqual(*v.Config, own) {
		t.Fatalf("Get config = %+v, want the caller's section %v", v, own)
	}
}

// TestGetReturnsTheHostsRefusal: a `get` the host denies comes back as the host's status, never as
// an empty value (D-PROTO-12).
func TestGetReturnsTheHostsRefusal(t *testing.T) {
	e := newHostStore(t, nil)
	_, err := e.Get(context.Background(), spec.StoreKeyWire{State: &spec.StateKey{Identity: "comfyui", Name: "binding"}})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("Get state with no scope: %v, want PermissionDenied", err)
	}
}
