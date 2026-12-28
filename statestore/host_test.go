package statestore_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
	"github.com/opencharly/spec/statestore"
)

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	return b
}

// ownsComfyui is a scope whose calling plugin owns exactly the kind of the deployment "comfyui".
func ownsComfyui() *statestore.Scope {
	return &statestore.Scope{OwnsKind: func(id spec.Ref) bool { return id == "comfyui" }}
}

func TestServeStateRoundTripUnderAPermittingScope(t *testing.T) {
	s := open(t)
	sc := ownsComfyui()
	key := spec.StateKey{Identity: "comfyui", Name: "binding"}

	_, err := s.ServeGet(sc, &pb.GetInput{Get: mustJSON(t, spec.StoreKeyWire{State: &key})})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("get before put: code %v (%v), want NotFound", status.Code(err), err)
	}
	value := spec.Opaque{"env": map[string]any{}}
	put, err := s.ServePut(sc, &pb.PutInput{Put: mustJSON(t, spec.PutInputWire{State: &value, Key: key})})
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	var po spec.PutOutput
	_ = json.Unmarshal(put.GetPut(), &po)
	if want, _ := statestore.Digest(value); po.Digest != want {
		t.Fatalf("put digest %s, want %s", po.Digest, want)
	}
	got, err := s.ServeGet(sc, &pb.GetInput{Get: mustJSON(t, spec.StoreKeyWire{State: &key})})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	var gv spec.StoreValueWire
	_ = json.Unmarshal(got.GetGet(), &gv)
	if gv.State == nil {
		t.Fatal("get returned no state arm")
	}
	if d, _ := statestore.Digest(*gv.State); d != po.Digest {
		t.Fatalf("get returned %v, want the value put", gv.State)
	}

	rev, _ := s.Revision("comfyui")
	stale, _ := statestore.Digest("not the current set")
	if _, err := s.ServeCommit(sc, &pb.CommitInput{Commit: mustJSON(t, spec.CommitInput{Identity: "comfyui", Revision: stale})}); status.Code(err) != codes.Aborted {
		t.Fatalf("a stale commit: code %v (%v), want Aborted", status.Code(err), err)
	}
	if _, err := s.ServeCommit(sc, &pb.CommitInput{Commit: mustJSON(t, spec.CommitInput{Identity: "comfyui", Revision: rev, Record: []spec.StateRecord{}})}); err != nil {
		t.Fatalf("a current commit: %v", err)
	}
}

// TestStateIsDeniedOutsideTheCallersKind is D-PROTO-12: a request with no scope, or naming a
// deployment the caller's plugin does not own, is denied — and denied BEFORE the store is touched.
func TestStateIsDeniedOutsideTheCallersKind(t *testing.T) {
	s := open(t)
	key := spec.StateKey{Identity: "openwebui", Name: "binding"}
	for name, sc := range map[string]*statestore.Scope{"no scope": nil, "another deployment's kind": ownsComfyui(), "a scope with no owner func": {}} {
		if _, err := s.ServeGet(sc, &pb.GetInput{Get: mustJSON(t, spec.StoreKeyWire{State: &key})}); status.Code(err) != codes.PermissionDenied {
			t.Errorf("%s: get code %v (%v), want PermissionDenied", name, status.Code(err), err)
		}
		if _, err := s.ServePut(sc, &pb.PutInput{Put: mustJSON(t, spec.PutInputWire{State: &spec.Opaque{}, Key: key})}); status.Code(err) != codes.PermissionDenied {
			t.Errorf("%s: put code %v (%v), want PermissionDenied", name, status.Code(err), err)
		}
		if _, err := s.ServeCommit(sc, &pb.CommitInput{Commit: mustJSON(t, spec.CommitInput{Identity: "openwebui"})}); status.Code(err) != codes.PermissionDenied {
			t.Errorf("%s: commit code %v (%v), want PermissionDenied", name, status.Code(err), err)
		}
	}
	if _, err := s.Get(key); err == nil {
		t.Fatal("a denied put wrote a record")
	}
}

// TestAnUnservedRowIsRefusedByItsName: a row this package does not serve answers `unavailable`
// with the row's name — never a panic and never an empty value — and a request that names no row
// is invalid.
func TestAnUnservedRowIsRefusedByItsName(t *testing.T) {
	s := open(t)
	sc := ownsComfyui()
	for name, key := range map[string]spec.StoreKeyWire{
		"content": {Content: spec.Digest("sha256:" + strings.Repeat("a", 64))},
		"secret":  {Secret: "comfy-api-token"},
		// D-PROTO-22
		"artifact": {Artifact: spec.Digest("sha256:" + strings.Repeat("a", 64))},
		// D-VAL-31
		"grant": {Grant: &spec.GrantKey{Identity: "web.db"}},
		// D-PUB-4
		"publication": {Publication: &spec.GrantKey{Identity: "web.db"}},
		// D-PROTO-17, D-PROTO-18, D-PROTO-21
		"document": {Document: &struct{}{}},
		"node":     {Node: &spec.NodeKey{Kind: []spec.Word{"skill"}}},
		"release":  {Release: "opencharly/plugin-box"},
		// D-PROTO-25
		"command": {Command: &struct{}{}},
		// D-PROTO-24
		"host_path": {HostPath: "$CHARLY_DATA_HOME/volume/shop"},
		// D-PROTO-19
		"local_document": {LocalDocument: &struct{}{}},
		// D-PROTO-23
		"plugin_package": {PluginPackage: &struct{}{}},
	} {
		_, err := s.ServeGet(sc, &pb.GetInput{Get: mustJSON(t, key)})
		if status.Code(err) != codes.Unavailable || !strings.Contains(err.Error(), "the "+name+" store row") {
			t.Errorf("get %s: %v, want Unavailable naming the %s row", name, err, name)
		}
	}
	for name, put := range map[string]spec.PutInputWire{
		"secret":   {Secret: new(spec.Base64("")), Key: "x"},
		"artifact": {Artifact: "/var/tmp/build/image"},
		"local_document": {LocalDocument: &spec.LocalDocument{
			Content: "e30=", Read: spec.Digest("sha256:" + strings.Repeat("a", 64)),
		}, Key: struct{}{}},
	} {
		_, err := s.ServePut(sc, &pb.PutInput{Put: mustJSON(t, put)})
		if status.Code(err) != codes.Unavailable || !strings.Contains(err.Error(), "the "+name+" store row") {
			t.Errorf("put %s: %v, want Unavailable naming the %s row", name, err, name)
		}
	}
	if _, err := s.ServeGet(sc, &pb.GetInput{Get: []byte(`{}`)}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("get without a row: code %v (%v), want InvalidArgument", status.Code(err), err)
	}
	if _, err := s.ServePut(sc, &pb.PutInput{Put: []byte(`{}`)}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("put without a row: code %v (%v), want InvalidArgument", status.Code(err), err)
	}
}

// TestAnEmptyStateRecordIsServedAsAPresentArm: an empty record (a deployment with no bindings) is a
// real value, so a permitted put of it is stored and read back, never answered as an unknown row.
func TestAnEmptyStateRecordIsServedAsAPresentArm(t *testing.T) {
	s := open(t)
	sc := ownsComfyui()
	key := spec.StateKey{Identity: "comfyui", Name: "binding"}
	if _, err := s.ServePut(sc, &pb.PutInput{Put: mustJSON(t, spec.PutInputWire{State: &spec.Opaque{}, Key: key})}); err != nil {
		t.Fatalf("put of an empty record: %v", err)
	}
	got, err := s.ServeGet(sc, &pb.GetInput{Get: mustJSON(t, spec.StoreKeyWire{State: &key})})
	if err != nil {
		t.Fatalf("get of an empty record: %v", err)
	}
	var gv spec.StoreValueWire
	_ = json.Unmarshal(got.GetGet(), &gv)
	if gv.State == nil || len(*gv.State) != 0 {
		t.Fatalf("get returned %s, want a present, empty state arm", got.GetGet())
	}
}

// TestTheConfigRowServesTheCallersOwnSection: a `config` get answers exactly the section the host
// resolved for the caller (D-STORE-2), permitted with no deployment scope (§4.6 "`config`: always").
func TestTheConfigRowServesTheCallersOwnSection(t *testing.T) {
	s := open(t)
	own := spec.Opaque{"retention": map[string]any{"image": float64(3)}}
	rep, err := s.ServeGet(&statestore.Scope{Config: own}, &pb.GetInput{Get: mustJSON(t, spec.StoreKeyWire{Config: &struct{}{}})})
	if err != nil {
		t.Fatalf("get config: %v", err)
	}
	var got spec.StoreValueWire
	if err := json.Unmarshal(rep.GetGet(), &got); err != nil {
		t.Fatalf("decode #StoreValue: %v", err)
	}
	if got.Config == nil || !reflect.DeepEqual(*got.Config, own) || got.State != nil {
		t.Fatalf("get config = %s, want exactly the caller's section %v", rep.GetGet(), own)
	}
}

// TestTheConfigRowOfACallerWithNoSectionIsAPresentEmptyArm: a caller with no section, and a request
// the host scoped with nothing at all, get `{}` keyed by the config store, never an absent arm.
func TestTheConfigRowOfACallerWithNoSectionIsAPresentEmptyArm(t *testing.T) {
	s := open(t)
	for name, sc := range map[string]*statestore.Scope{"no section": {}, "no scope": nil} {
		rep, err := s.ServeGet(sc, &pb.GetInput{Get: mustJSON(t, spec.StoreKeyWire{Config: &struct{}{}})})
		if err != nil {
			t.Fatalf("%s: get config: %v", name, err)
		}
		if string(rep.GetGet()) != `{"config":{}}` {
			t.Errorf("%s: get config = %s, want {\"config\":{}}", name, rep.GetGet())
		}
	}
}
