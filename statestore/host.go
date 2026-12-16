package statestore

import (
	"encoding/json"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/opencharly/spec/climodel"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// host.go serves the host's `get`, `put` and `commit` methods for `state`, `config` and `record`
// on the one method-table service (D-PROTO-1). Charly's
// server delegates those three rows here, so the serving logic lives once, beside the store.
//
// PERMISSION (D-PROTO-12, the §4.6 "Permitted when" column): a `state` get, put or commit is allowed
// only when "the caller's plugin owns that deployment's kind". The host derives that from the call it
// serves — never from anything the plugin asserts — and hands it here as a Scope. A request with no
// Scope, or one naming a deployment the scope does not cover, is answered PermissionDenied: the
// table's `denied`.
//
// CONFIG (the §4.6 `config` row, D-STORE-2): a `get` with the `config` key answers the caller's own
// section of the local document, always permitted and read only. The host resolves that section from
// the plugin the request's socket belongs to and hands it here in the Scope; a caller with no section
// gets the empty record `{}`, a present arm.
//
// THE OTHER ROWS. `content` and `secret` are rows of the same table with no server-side store; they
// answer Unimplemented naming opencharly/charly#1362, which tracks them — an explicit, named refusal,
// never a nil-embedded panic and never a silent empty value.

// unservedRows is the issue the unserved store rows name.
const unservedRows = "opencharly/charly#1362"

// Scope is what the host knows about the call a host request serves (D-PROTO-12).
type Scope struct {
	// OwnsKind reports whether the calling plugin owns the kind of the deployment named identity.
	OwnsKind func(identity spec.Ref) bool
	// Config is the calling plugin's own section of the local document, which the host resolves
	// from the plugin the request's socket belongs to (D-PROTO-12, D-STORE-2); nil when it has none.
	Config spec.Opaque
	// RecordPlugin is the stable logical plugin selected by the host, never from a wire field.
	RecordPlugin string
}

// section is the caller's own section the `config` row answers: the empty record when it has none.
func (sc *Scope) section() spec.Opaque {
	if sc == nil || sc.Config == nil {
		return spec.Opaque{}
	}
	return sc.Config
}

func (sc *Scope) permits(identity spec.Ref) bool {
	return sc != nil && sc.OwnsKind != nil && sc.OwnsKind(identity)
}

// ServeGet answers a host `get`.
func (s *Store) ServeGet(scope *Scope, in *pb.GetInput) (*pb.GetOutput, error) {
	var key spec.StoreKeyWire
	if err := json.Unmarshal(in.GetGet(), &key); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "decode #StoreKey: %v", err)
	}
	if key.Record != "" {
		if err := climodel.DecodeGeneratedJSON("#StoreKey", in.GetGet(), &key); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "decode #StoreKey: %v", err)
		}
		return s.getPluginRecord(scope, key.Record)
	}
	if key.Config != nil {
		section := scope.section()
		out, err := json.Marshal(spec.StoreValueWire{Config: &section})
		if err != nil {
			return nil, status.Errorf(codes.Internal, "encode #StoreValue: %v", err)
		}
		return &pb.GetOutput{Get: out}, nil
	}
	if key.State == nil {
		return nil, unserved(key.Content != "", key.Secret != "")
	}
	if !scope.permits(key.State.Identity) {
		return nil, denied(key.State.Identity)
	}
	v, err := s.Get(*key.State)
	if err != nil {
		return nil, grpcError(err)
	}
	out, err := json.Marshal(spec.StoreValueWire{State: &v})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "encode #StoreValue: %v", err)
	}
	return &pb.GetOutput{Get: out}, nil
}

// ServePut answers a host `put`.
func (s *Store) ServePut(scope *Scope, in *pb.PutInput) (*pb.PutOutput, error) {
	var put spec.PutInputWire
	if err := json.Unmarshal(in.GetPut(), &put); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "decode #PutInput: %v", err)
	}
	if put.Record != nil {
		if err := climodel.DecodeGeneratedJSON("#PutInput", in.GetPut(), &put); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "decode #PutInput: %v", err)
		}
		name, ok := put.Key.(string)
		if !ok {
			return nil, status.Error(codes.InvalidArgument, "record key must be a name")
		}
		return s.putPluginRecord(scope, spec.Name(name), *put.Record)
	}
	if put.State == nil {
		return nil, unserved(put.Content != "", put.Secret != "")
	}
	raw, err := json.Marshal(put.Key)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "decode the state key: %v", err)
	}
	var key spec.StateKey
	if err := json.Unmarshal(raw, &key); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "decode the state key: %v", err)
	}
	if !scope.permits(key.Identity) {
		return nil, denied(key.Identity)
	}
	digest, err := s.Put(key, *put.State)
	if err != nil {
		return nil, grpcError(err)
	}
	out, err := json.Marshal(spec.PutOutput{Digest: digest})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "encode #PutOutput: %v", err)
	}
	return &pb.PutOutput{Put: out}, nil
}

// ServeCommit answers a host `commit`.
func (s *Store) ServeCommit(scope *Scope, in *pb.CommitInput) (*pb.CommitOutput, error) {
	var c spec.StateCommitInput
	if err := json.Unmarshal(in.GetCommit(), &c); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "decode #StateCommitInput: %v", err)
	}
	if !scope.permits(c.Identity) {
		return nil, denied(c.Identity)
	}
	if err := s.Commit(c); err != nil {
		return nil, grpcError(err)
	}
	return &pb.CommitOutput{}, nil
}

func denied(identity spec.Ref) error {
	return status.Errorf(codes.PermissionDenied, "denied: the calling plugin does not own the kind of deployment %q (D-PROTO-12)", identity)
}

func unserved(content, secret bool) error {
	row := "an empty"
	switch {
	case content:
		row = "the content"
	case secret:
		row = "the secret"
	}
	return status.Errorf(codes.Unimplemented, "%s store row is not served by this host (%s); it serves the state and config rows", row, unservedRows)
}

func grpcError(err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, ErrStaleRevision):
		return status.Error(codes.Aborted, err.Error())
	case errors.Is(err, ErrInvalidKey):
		return status.Error(codes.InvalidArgument, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}
