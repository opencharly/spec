package statestore

import (
	"encoding/json"
	"errors"

	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/climodel"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// host.go serves the host's `get`, `put`, `list`, `delete` and `commit` methods for `state`, `config` and
// `record` and host-supplied content on the one method-table service (D-PROTO-1). Charly's
// server delegates these rows here, so the serving logic lives once, beside the store.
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
// The host supplies the content backend; a host without one refuses the content row. A request
// for a row that core answers itself is refused here by that row's name.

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
	if arms := contentEnvelope(in.GetGet()); arms != nil {
		return s.getContent(arms)
	}
	var key spec.StoreKeyWire
	if err := json.Unmarshal(in.GetGet(), &key); err != nil {
		return nil, callerror.Errorf("invalid", "decode #StoreKey: %v", err)
	}
	if key.Record != "" {
		if err := climodel.DecodeReceivedJSON("#StoreKey", in.GetGet(), &key); err != nil {
			return nil, callerror.Errorf("invalid", "decode #StoreKey: %v", err)
		}
		return s.getPluginRecord(scope, key.Record)
	}
	if key.Config != nil {
		section := scope.section()
		out, err := json.Marshal(spec.StoreValueWire{Config: &section})
		if err != nil {
			return nil, callerror.Errorf("internal", "encode #StoreValue: %v", err)
		}
		return &pb.GetOutput{Get: out}, nil
	}
	if key.State == nil {
		return nil, unserved(unservedKey(key))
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
		return nil, callerror.Errorf("internal", "encode #StoreValue: %v", err)
	}
	return &pb.GetOutput{Get: out}, nil
}

// ServePut answers a host `put`.
func (s *Store) ServePut(scope *Scope, in *pb.PutInput) (*pb.PutOutput, error) {
	if arms := contentEnvelope(in.GetPut()); arms != nil {
		return s.putContent(arms)
	}
	var put spec.PutInputWire
	if err := json.Unmarshal(in.GetPut(), &put); err != nil {
		return nil, callerror.Errorf("invalid", "decode #PutInput: %v", err)
	}
	if put.Record != nil {
		if err := climodel.DecodeReceivedJSON("#PutInput", in.GetPut(), &put); err != nil {
			return nil, callerror.Errorf("invalid", "decode #PutInput: %v", err)
		}
		name, ok := put.Key.(string)
		if !ok {
			return nil, callerror.Errorf("invalid", "record key must be a name")
		}
		return s.putPluginRecord(scope, spec.Name(name), *put.Record)
	}
	if put.State == nil {
		return nil, unserved(unservedPut(put))
	}
	raw, err := json.Marshal(put.Key)
	if err != nil {
		return nil, callerror.Errorf("invalid", "decode the state key: %v", err)
	}
	var key spec.StateKey
	if err := json.Unmarshal(raw, &key); err != nil {
		return nil, callerror.Errorf("invalid", "decode the state key: %v", err)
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
		return nil, callerror.Errorf("internal", "encode #PutOutput: %v", err)
	}
	return &pb.PutOutput{Put: out}, nil
}

// ServeList answers a host `list` (D-PROTO-20).
func (s *Store) ServeList(scope *Scope, in *pb.ListInput) (*pb.ListOutput, error) {
	var list spec.ListInput
	if err := climodel.DecodeReceivedJSON("#ListInput", in.GetList(), &list); err != nil {
		return nil, callerror.Errorf("invalid", "decode #ListInput: %v", err)
	}
	if list.Store != "record" {
		return nil, unserved(list.Store)
	}
	return s.listPluginRecords(scope)
}

// ServeDelete answers a host `delete` (D-PROTO-20).
func (s *Store) ServeDelete(scope *Scope, in *pb.DeleteInput) (*pb.DeleteOutput, error) {
	var entry spec.DeleteInputWire
	if err := climodel.DecodeReceivedJSON("#DeleteInput", in.GetDelete(), &entry); err != nil {
		return nil, callerror.Errorf("invalid", "decode #DeleteInput: %v", err)
	}
	if entry.Record == "" {
		return nil, unserved("secret")
	}
	return s.deletePluginRecord(scope, entry.Record)
}

// ServeCommit answers a host `commit`.
func (s *Store) ServeCommit(scope *Scope, in *pb.CommitInput) (*pb.CommitOutput, error) {
	var c spec.CommitInput
	if err := json.Unmarshal(in.GetCommit(), &c); err != nil {
		return nil, callerror.Errorf("invalid", "decode #CommitInput: %v", err)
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
	return callerror.Errorf("denied", "the calling plugin does not own the kind of deployment %q (D-PROTO-12)", identity)
}

// unservedKey names the row of a key no store here answers; it is empty when the key names none.
func unservedKey(key spec.StoreKeyWire) string {
	switch {
	case key.Artifact != "":
		return "artifact"
	case key.Secret != "":
		return "secret"
	case key.Grant != nil:
		return "grant"
	case key.Publication != nil:
		return "publication"
	case key.Document != nil:
		return "document"
	case key.Node != nil:
		return "node"
	case key.Command != nil:
		return "command"
	case key.Release != "":
		return "release"
	case key.HostPath != "":
		return "host_path"
	case key.LocalDocument != nil:
		return "local_document"
	case key.PluginPackage != nil:
		return "plugin_package"
	}
	return ""
}

// unservedPut names the row of a put no store here answers; it is empty when the put names none.
func unservedPut(put spec.PutInputWire) string {
	switch {
	case put.Artifact != "":
		return "artifact"
	case put.Secret != nil:
		return "secret"
	case put.LocalDocument != nil:
		return "local_document"
	}
	return ""
}

func unserved(row string) error {
	if row == "" {
		return callerror.Errorf("invalid", "the request names no store row")
	}
	return callerror.Errorf("unavailable", "the %s store row is not served by this host", row)
}

func grpcError(err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return callerror.Errorf("not_found", "%s", err)
	case errors.Is(err, ErrStaleRevision):
		return callerror.Errorf("conflict", "%s", err)
	case errors.Is(err, ErrInvalidKey):
		return callerror.Errorf("invalid", "%s", err)
	default:
		return callerror.Errorf("internal", "%s", err)
	}
}
