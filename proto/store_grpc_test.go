package proto_test

// store_grpc_test.go — the METHOD half of the host-store port (opencharly/spec#370 phase B1): the
// host `get`, `put` and `state_commit` (DESIGN §4.6, M8, D-DEP-5) called over a real gRPC
// connection, so deleting a generated method or handler fails here — a payload-only test would not.
//
// In-process over bufconn: no port, no external service, nothing to skip (R8: the service under
// test is one this test starts).
//
// What it asserts:
//  1. `put` of a state record returns a digest, and `get` of the same #StateKey returns the value —
//     the round trip carries the payload through StorePutRequest/StoreGetReply untouched;
//  2. a missing entry crosses as gRPC NotFound, never as an empty value;
//  3. `state_commit` with a stale revision crosses as gRPC Aborted (D-DEP-4), and a current one
//     replaces the deployment's records.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// stateHost is a stub host: an in-memory state store keyed by identity then record name, with a
// revision per identity (the digest of its committed records).
type stateHost struct {
	pb.UnimplementedExecutorServiceServer
	state map[spec.Ref]map[spec.Name]spec.Opaque
}

func digestOf(v any) spec.Digest {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return spec.Digest("sha256:" + hex.EncodeToString(sum[:]))
}

func (h *stateHost) revision(id spec.Ref) spec.Digest { return digestOf(h.state[id]) }

func (h *stateHost) Get(_ context.Context, in *pb.StoreGetRequest) (*pb.StoreGetReply, error) {
	var key spec.StoreKeyWire
	if err := json.Unmarshal(in.GetInputJson(), &key); err != nil || key.State == nil {
		return nil, status.Errorf(codes.InvalidArgument, "decode #StoreKey: %v", err)
	}
	v, ok := h.state[key.State.Identity][key.State.Name]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "no state %s/%s", key.State.Identity, key.State.Name)
	}
	out, _ := json.Marshal(spec.StoreValueWire{State: &v})
	return &pb.StoreGetReply{OutputJson: out}, nil
}

func (h *stateHost) Put(_ context.Context, in *pb.StorePutRequest) (*pb.StorePutReply, error) {
	var put spec.PutInputWire
	if err := json.Unmarshal(in.GetInputJson(), &put); err != nil || put.State == nil {
		return nil, status.Errorf(codes.InvalidArgument, "decode #PutInput: %v", err)
	}
	raw, _ := json.Marshal(put.Key)
	var key spec.StateKey
	if err := json.Unmarshal(raw, &key); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "decode the state key: %v", err)
	}
	if h.state[key.Identity] == nil {
		h.state[key.Identity] = map[spec.Name]spec.Opaque{}
	}
	h.state[key.Identity][key.Name] = *put.State
	out, _ := json.Marshal(spec.PutOutput{Digest: digestOf(*put.State)})
	return &pb.StorePutReply{OutputJson: out}, nil
}

func (h *stateHost) StateCommit(_ context.Context, in *pb.StateCommitRequest) (*pb.Empty, error) {
	var c spec.StateCommitInput
	if err := json.Unmarshal(in.GetInputJson(), &c); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "decode #StateCommitInput: %v", err)
	}
	if c.Revision != h.revision(c.Identity) {
		return nil, status.Errorf(codes.Aborted, "stale revision %s for %s", c.Revision, c.Identity)
	}
	next := map[spec.Name]spec.Opaque{}
	for _, r := range c.Record {
		next[r.Name] = r.Value
	}
	h.state[c.Identity] = next
	return &pb.Empty{}, nil
}

func dialStateHost(t *testing.T, h *stateHost) pb.ExecutorServiceClient {
	t.Helper()
	return pb.NewExecutorServiceClient(dialBufconn(t, func(gs *grpc.Server) { pb.RegisterExecutorServiceServer(gs, h) }))
}

func TestHostStoreMethodsRoundTrip(t *testing.T) {
	h := &stateHost{state: map[spec.Ref]map[spec.Name]spec.Opaque{}}
	c := dialStateHost(t, h)
	ctx := context.Background()
	key := spec.StateKey{Identity: "comfyui", Name: "binding"}

	// 2. missing → NotFound
	getIn, _ := json.Marshal(spec.StoreKeyWire{State: &key})
	if _, err := c.Get(ctx, &pb.StoreGetRequest{InputJson: getIn}); status.Code(err) != codes.NotFound {
		t.Fatalf("get of a missing entry: code %v (%v), want NotFound", status.Code(err), err)
	}

	// 1. put → digest; get → the same value
	record := spec.Opaque{"env": map[string]any{"OLLAMA_HOST": map[string]any{
		"provided_by": "ollama", "binding": map[string]any{"path": "/run/charly/env.d/OLLAMA_HOST"},
	}}}
	putIn, _ := json.Marshal(spec.PutInputWire{State: &record, Key: key})
	rep, err := c.Put(ctx, &pb.StorePutRequest{InputJson: putIn})
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	var po spec.PutOutput
	if err := json.Unmarshal(rep.GetOutputJson(), &po); err != nil || po.Digest != digestOf(record) {
		t.Fatalf("put returned %q (%v), want the digest of the value %q", po.Digest, err, digestOf(record))
	}
	got, err := c.Get(ctx, &pb.StoreGetRequest{InputJson: getIn})
	if err != nil {
		t.Fatalf("get after put: %v", err)
	}
	var gv spec.StoreValueWire
	if err := json.Unmarshal(got.GetOutputJson(), &gv); err != nil {
		t.Fatalf("decode #StoreValue: %v", err)
	}
	if gv.State == nil || digestOf(*gv.State) != digestOf(record) {
		t.Fatalf("get returned %v, want the value put %v", gv.State, record)
	}

	// 3. stale revision → Aborted; current revision → records replaced
	stale, _ := json.Marshal(spec.StateCommitInput{Identity: "comfyui", Revision: digestOf("not the current state")})
	if _, err := c.StateCommit(ctx, &pb.StateCommitRequest{InputJson: stale}); status.Code(err) != codes.Aborted {
		t.Fatalf("commit with a stale revision: code %v (%v), want Aborted", status.Code(err), err)
	}
	current, _ := json.Marshal(spec.StateCommitInput{
		Identity: "comfyui", Revision: h.revision("comfyui"),
		Record: []spec.StateRecord{{Name: "binding", Value: map[string]any{}}},
	})
	if _, err := c.StateCommit(ctx, &pb.StateCommitRequest{InputJson: current}); err != nil {
		t.Fatalf("commit with the current revision: %v", err)
	}
	if v := h.state["comfyui"]["binding"]; len(v) != 0 {
		t.Fatalf("commit did not replace the record: %v", v)
	}
}

// TestAnEmptyStateArmSurvivesTheWire: an empty record (`{}`) is a real value — a deployment with no
// bindings, or an empty config section — so its arm must survive encoding. A plain map with omitempty drops it, and the decoder
// then sees no arm; the pointer arm keeps it present.
func TestAnEmptyStateArmSurvivesTheWire(t *testing.T) {
	empty := spec.Opaque{}
	for _, c := range []struct {
		name, arm string
		v         any
	}{
		{"#PutInput state", "state", spec.PutInputWire{State: &empty, Key: spec.StateKey{Identity: "comfyui", Name: "binding"}}},
		{"#StoreValue state", "state", spec.StoreValueWire{State: &empty}},
		{"#StoreValue config", "config", spec.StoreValueWire{Config: &empty}},
	} {
		b, err := json.Marshal(c.v)
		if err != nil {
			t.Fatalf("%s: encode: %v", c.name, err)
		}
		var back map[string]json.RawMessage
		if err := json.Unmarshal(b, &back); err != nil {
			t.Fatalf("%s: decode: %v", c.name, err)
		}
		if got, ok := back[c.arm]; !ok || string(got) != "{}" {
			t.Errorf("%s: the empty %s arm was dropped on the wire: %s", c.name, c.arm, b)
		}
		if len(back) != map[bool]int{true: 2, false: 1}[c.name == "#PutInput state"] {
			t.Errorf("%s: want exactly the one value arm (plus key for a put), got %s", c.name, b)
		}
	}
}
