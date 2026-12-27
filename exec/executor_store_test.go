package exec_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/exec"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
	"github.com/opencharly/spec/statestore"
)

// hostStore is an in-proc CharlyClient whose store methods are the host's own serving logic.
type hostStore struct {
	pb.CharlyClient
	st        *statestore.Store
	scope     *statestore.Scope
	getHdr    []byte
	putHdr    []byte
	commitHdr []byte
	listHdr   []byte
	deleteHdr []byte
}

func (h *hostStore) List(_ context.Context, in *pb.ListInput, _ ...grpc.CallOption) (*pb.ListOutput, error) {
	h.listHdr = append([]byte(nil), in.GetHeaderJson()...)
	return h.st.ServeList(h.scope, in)
}

func (h *hostStore) Delete(_ context.Context, in *pb.DeleteInput, _ ...grpc.CallOption) (*pb.DeleteOutput, error) {
	h.deleteHdr = append([]byte(nil), in.GetHeaderJson()...)
	return h.st.ServeDelete(h.scope, in)
}

func (h *hostStore) Commit(_ context.Context, in *pb.CommitInput, _ ...grpc.CallOption) (*pb.CommitOutput, error) {
	h.commitHdr = append([]byte(nil), in.GetHeaderJson()...)
	rep, err := h.st.ServeCommit(h.scope, in)
	if err != nil {
		return nil, err
	}
	return rep, nil
}

func (h *hostStore) Get(_ context.Context, in *pb.GetInput, _ ...grpc.CallOption) (*pb.GetOutput, error) {
	h.getHdr = append([]byte(nil), in.GetHeaderJson()...)
	rep, err := h.st.ServeGet(h.scope, in)
	if err != nil {
		return nil, err
	}
	return rep, nil
}

func (h *hostStore) Put(_ context.Context, in *pb.PutInput, _ ...grpc.CallOption) (*pb.PutOutput, error) {
	h.putHdr = append([]byte(nil), in.GetHeaderJson()...)
	rep, err := h.st.ServePut(h.scope, in)
	if err != nil {
		return nil, err
	}
	return rep, nil
}

func newHostStore(t *testing.T, scope *statestore.Scope) *exec.Executor {
	t.Helper()
	e, _ := newHostStoreWithCapture(t, scope)
	return e
}

func newHostStoreWithCapture(t *testing.T, scope *statestore.Scope) (*exec.Executor, *hostStore) {
	t.Helper()
	st, err := statestore.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := &hostStore{st: st, scope: scope}
	return exec.NewInProcExecutor(h, "web"), h
}

// D-PROTO-20: a plugin lists its records and deletes one under the call it serves.
func TestListAndDeleteReachTheCallersRecords(t *testing.T) {
	t.Setenv("CHARLY_STATE_HOME", t.TempDir())
	st, err := statestore.OpenDefault()
	if err != nil {
		t.Fatal(err)
	}
	h := &hostStore{st: st, scope: &statestore.Scope{RecordPlugin: "github.com/example/plugin-a"}}
	e := exec.NewInProcExecutor(h, "web")
	ctx := exec.ContextWithCallHeader(t.Context(), exec.CallHeader{CallID: "c1", Key: "subcommand:demo"})
	for _, name := range []string{"two", "one"} {
		if _, err := e.Put(ctx, spec.PutInputWire{Record: &spec.Opaque{}, Key: name}); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := e.List(ctx, spec.ListInput{Store: "record"}); err != nil || !reflect.DeepEqual(got.Name, []spec.Name{"one", "two"}) {
		t.Fatalf("listed %v, %v", got.Name, err)
	}
	if err := e.Delete(ctx, spec.DeleteInputWire{Record: "one"}); err != nil {
		t.Fatal(err)
	}
	if got, err := e.List(ctx, spec.ListInput{Store: "record"}); err != nil || !reflect.DeepEqual(got.Name, []spec.Name{"two"}) {
		t.Fatalf("after the delete %v, %v", got.Name, err)
	}
	if err := e.Delete(ctx, spec.DeleteInputWire{Record: "one"}); status.Code(err) != codes.NotFound {
		t.Errorf("a second delete: %v", err)
	}
	for name, raw := range map[string][]byte{"list": h.listHdr, "delete": h.deleteHdr} {
		var got exec.CallHeader
		if err := json.Unmarshal(raw, &got); err != nil || got.CallID != "c1" {
			t.Errorf("%s sent the header %s, %v", name, raw, err)
		}
	}
}

// TestGetAndPutCarryTheServedCallHeader proves D-PROTO-12 on the store rows: a plugin serving
// call c1 threads its header on ctx so Get and Put send it in header_json for core to derive the
// caller's permissions from the core call record.
func TestGetAndPutCarryTheServedCallHeader(t *testing.T) {
	e, h := newHostStoreWithCapture(t, &statestore.Scope{OwnsKind: func(identity spec.Ref) bool { return identity == "web" }})
	ctx := exec.ContextWithCallHeader(context.Background(), exec.CallHeader{
		CallID: "c1", Key: "kind:pod", Project: "sha256:" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	})
	record := spec.Opaque{"phase": "ready"}
	key := spec.StateKey{Identity: "web", Name: "binding"}
	if _, err := e.Put(ctx, spec.PutInputWire{State: &record, Key: key}); err != nil {
		t.Fatalf("Put under call header: %v", err)
	}
	if _, err := e.Get(ctx, spec.StoreKeyWire{State: &key}); err != nil {
		t.Fatalf("Get under call header: %v", err)
	}
	rev, err := h.st.Revision("web")
	if err != nil {
		t.Fatalf("revision: %v", err)
	}
	if err := e.Commit(ctx, spec.CommitInput{Identity: "web", Revision: rev, Record: []spec.StateRecord{}}); err != nil {
		t.Fatalf("Commit under call header: %v", err)
	}
	for name, raw := range map[string][]byte{"get": h.getHdr, "put": h.putHdr, "commit": h.commitHdr} {
		if len(raw) == 0 {
			t.Fatalf("%s sent no header_json (D-PROTO-12)", name)
		}
		var got exec.CallHeader
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("%s header_json decode: %v", name, err)
		}
		if got.CallID != "c1" || got.Key != "kind:pod" || got.Project == "" {
			t.Fatalf("%s header_json = %+v, want call c1 key kind:pod and project", name, got)
		}
	}
}

// TestGetReturnsTheCallersOwnConfigSection: a plugin's `get {config: {}}` comes back keyed by the
// config store, carrying the section the host resolved for it (DESIGN §4.6, D-STORE-2).
func TestGetReturnsTheCallersOwnConfigSection(t *testing.T) {
	own := spec.Opaque{"retention": map[string]any{"image": int64(3)}}
	e := newHostStore(t, &statestore.Scope{Config: own})
	v, err := e.Get(context.Background(), spec.StoreKeyWire{Config: &struct{}{}})
	if err != nil {
		t.Fatalf("Get config: %v", err)
	}
	if v.Config == nil || !reflect.DeepEqual(*v.Config, own) {
		t.Fatalf("Get config = %#v, want the caller's section %#v", *v.Config, own)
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

// answers is a CharlyClient whose `get` answers reply and keeps the key it was asked for.
type answers struct {
	pb.CharlyClient
	reply *pb.GetOutput
	err   error
	key   string
}

func (a *answers) Get(_ context.Context, in *pb.GetInput, _ ...grpc.CallOption) (*pb.GetOutput, error) {
	a.key = string(in.GetGet())
	return a.reply, a.err
}

// TestGetReadsTheDocumentsOfTheProject: a command asks for the `document` store and gets each
// document with the places of its references (D-PROTO-17).
func TestGetReadsTheDocumentsOfTheProject(t *testing.T) {
	c := &answers{reply: &pb.GetOutput{Get: []byte(`{"document":[{"file":"charly.yml","node":[],"reference":[{"repo":"opencharly/plugin-box","tag":"v2026.356.0723","line":2,"column":8}]}]}`)}}
	v, err := exec.NewInProcExecutor(c, "web").Get(context.Background(), spec.StoreKeyWire{Document: &struct{}{}})
	if err != nil {
		t.Fatal(err)
	}
	if c.key != `{"document":{}}` {
		t.Errorf("asked for %s, want the document store", c.key)
	}
	want := []spec.DocumentReport{{File: "charly.yml", Node: []spec.NodePlace{}, Reference: &[]spec.ReferencePlace{
		{Repo: "opencharly/plugin-box", Tag: "v2026.356.0723", Line: 2, Column: 8},
	}}}
	if v.Document == nil || !reflect.DeepEqual(*v.Document, want) {
		t.Errorf("Get document = %+v, want %+v", v.Document, want)
	}
}

// TestGetSaysWhyAReleaseIsNotKnown: the error of a call reaches the plugin with its code and message
// (D-PROTO-7, D-PROTO-18).
func TestGetSaysWhyAReleaseIsNotKnown(t *testing.T) {
	c := &answers{err: callerror.Errorf("unavailable", "example.org does not answer")}
	_, err := exec.NewInProcExecutor(c, "web").Get(context.Background(), spec.StoreKeyWire{Release: "example.org/a/b"})
	if err == nil || err.Error() != "unavailable: example.org does not answer" {
		t.Errorf("Get release: %v, want the host's code and message", err)
	}
	if c.key != `{"release":"example.org/a/b"}` {
		t.Errorf("asked for %s, want the release of example.org/a/b", c.key)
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
