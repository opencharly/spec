package statestore

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestServePluginRecords(t *testing.T) {
	t.Setenv("CHARLY_STATE_HOME", t.TempDir())
	s, err := OpenDefault()
	if err != nil {
		t.Fatal(err)
	}
	get := &pb.GetInput{Get: []byte(`{"record":"cursor"}`)}
	a := &Scope{RecordPlugin: "github.com/example/plugin-a"}
	b := &Scope{RecordPlugin: "github.com/example/plugin-b"}
	in := &pb.PutInput{Put: []byte(`{"key":"cursor","record":{}}`)}
	if _, err := s.ServeGet(nil, get); status.Code(err) != codes.PermissionDenied {
		t.Fatal(err)
	}
	if _, err := s.ServePut(nil, in); status.Code(err) != codes.PermissionDenied {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.recordDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("denied calls opened record directory: %v", err)
	}
	out, err := s.ServePut(a, in)
	if err != nil {
		t.Fatal(err)
	}
	var digest spec.PutOutput
	if err := json.Unmarshal(out.GetPut(), &digest); err != nil {
		t.Fatal(err)
	}
	want, err := Digest(spec.Opaque{})
	if err != nil {
		t.Fatal(err)
	}
	if digest.Digest != want {
		t.Fatalf("digest %q, want %q", digest.Digest, want)
	}
	if _, err := s.ServeGet(b, get); status.Code(err) != codes.NotFound {
		t.Fatal(err)
	}
	if _, err := s.ServePut(b, &pb.PutInput{Put: []byte(`{"key":"cursor","record":{"value":"b"}}`)}); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenDefault()
	if err != nil {
		t.Fatal(err)
	}
	for caller, want := range map[*Scope]string{a: `{"record":{}}`, b: `{"record":{"value":"b"}}`} {
		got, err := reopened.ServeGet(caller, get)
		if err != nil || string(got.GetGet()) != want {
			t.Fatalf("get %s: %s %v", caller.RecordPlugin, got.GetGet(), err)
		}
	}
	recordStore, owner, err := s.pluginRecordStore(a, "cursor")
	if err != nil {
		t.Fatal(err)
	}
	if recordStore.Dir() == s.Dir() {
		t.Fatal("plugin records share the deployment directory")
	}
	stateKey := spec.StateKey{Identity: owner, Name: "cursor"}
	if _, err := s.Put(stateKey, spec.Opaque{"value": "deployment"}); err != nil {
		t.Fatal(err)
	}
	got, err := reopened.ServeGet(a, get)
	if err != nil || string(got.GetGet()) != `{"record":{}}` {
		t.Fatalf("deployment write changed plugin record: %s %v", got.GetGet(), err)
	}
	if _, err := s.ServeGet(a, &pb.GetInput{Get: []byte(`{"record":"cursor","config":{}}`)}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("mixed key: %v", err)
	}
	if _, err := s.ServePut(a, &pb.PutInput{Put: []byte(`{"key":"cursor","record":{},"unknown":true}`)}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("unknown field: %v", err)
	}
}
