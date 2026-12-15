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

// hostStore is an in-proc CharlyClient whose `get` and `put` are the host's own serving logic.
type hostStore struct {
	pb.CharlyClient
	st    *statestore.Store
	scope *statestore.Scope
}

func (h hostStore) Get(_ context.Context, in *pb.GetInput, _ ...grpc.CallOption) (*pb.GetOutput, error) {
	rep, err := h.st.ServeGet(h.scope, in)
	if err != nil {
		return nil, err
	}
	return rep, nil
}

func (h hostStore) Put(_ context.Context, in *pb.PutInput, _ ...grpc.CallOption) (*pb.PutOutput, error) {
	rep, err := h.st.ServePut(h.scope, in)
	if err != nil {
		return nil, err
	}
	return rep, nil
}

func newHostStore(t *testing.T, scope *statestore.Scope) *exec.Executor {
	t.Helper()
	st, err := statestore.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return exec.NewInProcExecutor(hostStore{st: st, scope: scope}, "web")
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

// TestPutWritesTheCallersDeploymentState: the provider of a deployment's kind writes a state record
// with `put` and reads it back with `get` (DESIGN §4.6, D-DEP-5).
func TestPutWritesTheCallersDeploymentState(t *testing.T) {
	e := newHostStore(t, &statestore.Scope{OwnsKind: func(identity spec.Ref) bool { return identity == "web" }})
	key := spec.StateKey{Identity: "web", Name: "ephemeral"}
	record := spec.Opaque{"timer": "web-ttl"}
	put, err := e.Put(context.Background(), spec.PutInputWire{State: &record, Key: key})
	if err != nil {
		t.Fatalf("Put state: %v", err)
	}
	if put.Digest == "" {
		t.Fatal("Put state returned no digest")
	}
	v, err := e.Get(context.Background(), spec.StoreKeyWire{State: &key})
	if err != nil {
		t.Fatalf("Get state: %v", err)
	}
	if v.State == nil || !reflect.DeepEqual(*v.State, record) {
		t.Fatalf("Get state = %+v, want the record %v", v, record)
	}
}

// TestPutReturnsTheHostsRefusal: a `put` for a deployment the call does not own is the host's
// status, and nothing is written (D-PROTO-12).
func TestPutReturnsTheHostsRefusal(t *testing.T) {
	e := newHostStore(t, nil)
	record := spec.Opaque{}
	_, err := e.Put(context.Background(), spec.PutInputWire{State: &record, Key: spec.StateKey{Identity: "web", Name: "ephemeral"}})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("Put state with no scope: %v, want PermissionDenied", err)
	}
}
