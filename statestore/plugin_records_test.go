package statestore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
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
	recordStore, owner, err := s.pluginRecordStore(a)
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

// D-PROTO-20: a plugin lists and deletes its own records only. The files of `one` and `one-more` have another order than
// the names.
func TestAPluginListsAndDeletesItsOwnRecords(t *testing.T) {
	t.Setenv("CHARLY_STATE_HOME", t.TempDir())
	s, err := OpenDefault()
	if err != nil {
		t.Fatal(err)
	}
	a, b := &Scope{RecordPlugin: "github.com/example/plugin-a"}, &Scope{RecordPlugin: "github.com/example/plugin-b"}
	list := func(scope *Scope) string {
		t.Helper()
		out, err := s.ServeList(scope, &pb.ListInput{List: []byte(`{"store":"record"}`)})
		if err != nil {
			t.Fatal(err)
		}
		return string(out.GetList())
	}
	remove := func(scope *Scope, entry string) codes.Code {
		_, err := s.ServeDelete(scope, &pb.DeleteInput{Delete: []byte(entry)})
		return status.Code(err)
	}
	if got := list(a); got != `{"name":[]}` {
		t.Errorf("a plugin without a record lists %s", got)
	}
	for scope, names := range map[*Scope][]string{a: {"one-more", "one"}, b: {"one"}} {
		for _, name := range names {
			if _, err := s.ServePut(scope, &pb.PutInput{Put: fmt.Appendf(nil, `{"key":%q,"record":{}}`, name)}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := list(a); got != `{"name":["one","one-more"]}` {
		t.Errorf("listed %s", got)
	}
	if got := remove(a, `{"record":"one"}`); got != codes.OK {
		t.Errorf("delete: %v", got)
	}
	if mine, other := list(a), list(b); mine != `{"name":["one-more"]}` || other != `{"name":["one"]}` {
		t.Errorf("after the delete: %s, and of the other plugin %s", mine, other)
	}
	if _, err := s.ServeGet(a, &pb.GetInput{Get: []byte(`{"record":"one"}`)}); status.Code(err) != codes.NotFound {
		t.Errorf("a get of the deleted record: %v", err)
	}
	for entry, want := range map[string]codes.Code{
		`{"record":"one"}`:                      codes.NotFound,
		`{"record":"../one"}`:                   codes.InvalidArgument,
		`{"state":{"identity":"a","name":"b"}}`: codes.InvalidArgument,
		`{"secret":"one"}`:                      codes.Unavailable,
	} {
		if got := remove(a, entry); got != want {
			t.Errorf("delete %s: %v, want %v", entry, got, want)
		}
	}
	if err := s.deleteValue("owner", "../one"); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("a delete of a name that leaves the directory: %v", err)
	}
	if got := remove(nil, `{"record":"one-more"}`); got != codes.PermissionDenied {
		t.Errorf("a delete by no plugin: %v", got)
	}
	for store, want := range map[string]codes.Code{"secret": codes.Unavailable, "state": codes.InvalidArgument} {
		if _, err := s.ServeList(a, &pb.ListInput{List: fmt.Appendf(nil, `{"store":%q}`, store)}); status.Code(err) != want {
			t.Errorf("a list of %s: %v, want %v", store, err, want)
		}
	}
	if _, err := s.ServeList(nil, &pb.ListInput{List: []byte(`{"store":"record"}`)}); status.Code(err) != codes.PermissionDenied {
		t.Errorf("a list by no plugin: %v", err)
	}
}

// A request that is not of its shape removes nothing and answers nothing.
func TestAMalformedRequestReachesNoRecord(t *testing.T) {
	t.Setenv("CHARLY_STATE_HOME", t.TempDir())
	s, err := OpenDefault()
	if err != nil {
		t.Fatal(err)
	}
	a := &Scope{RecordPlugin: "github.com/example/plugin-a"}
	if _, err := s.ServePut(a, &pb.PutInput{Put: []byte(`{"key":"a","record":{"n":1}}`)}); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`{"record":"a","secret":""}`, `{"record":"a","secret":null}`, `{"RECORD":"a"}`,
		`{"record":"x","record":"a"}`, `{"record":"a"} {}`, `{"record":""}`, `{}`, `null`, ``} {
		if _, err := s.ServeDelete(a, &pb.DeleteInput{Delete: []byte(key)}); status.Code(err) != codes.InvalidArgument {
			t.Errorf("delete %s: %v", key, err)
		}
		if _, err := s.ServeGet(a, &pb.GetInput{Get: []byte(key)}); status.Code(err) != codes.InvalidArgument {
			t.Errorf("get %s: %v", key, err)
		}
	}
	for _, put := range []string{`{"key":"a","record":{},"secret":""}`, `{"key":"a","record":{},"secret":null}`, `{"key":"a","RECORD":{}}`} {
		if _, err := s.ServePut(a, &pb.PutInput{Put: []byte(put)}); status.Code(err) != codes.InvalidArgument {
			t.Errorf("put %s: %v", put, err)
		}
	}
	if _, err := s.ServeList(a, &pb.ListInput{List: []byte(`{"STORE":"record"}`)}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("list: %v", err)
	}
	if got, err := s.ServeGet(a, &pb.GetInput{Get: []byte(`{"record":"a"}`)}); err != nil || string(got.GetGet()) != `{"record":{"n":1}}` {
		t.Errorf("the record afterwards: %s %v", got.GetGet(), err)
	}
}

// A delete waits while the records are read, so a reader of all of them never misses one between its name and its value.
func TestRecordsAreReadWholeWhileTheyGo(t *testing.T) {
	t.Setenv("CHARLY_STATE_HOME", t.TempDir())
	s, err := OpenDefault()
	if err != nil {
		t.Fatal(err)
	}
	a := &Scope{RecordPlugin: "github.com/example/plugin-a"}
	store, owner, err := s.pluginRecordStore(a)
	if err != nil {
		t.Fatal(err)
	}
	const writers, each = 4, 50
	for n := range writers * each {
		if _, err := s.ServePut(a, &pb.PutInput{Put: fmt.Appendf(nil, `{"key":"r%d","record":{}}`, n)}); err != nil {
			t.Fatal(err)
		}
	}
	var deletes sync.WaitGroup
	for w := range writers {
		deletes.Go(func() {
			for n := range each {
				if _, err := s.ServeDelete(a, &pb.DeleteInput{Delete: fmt.Appendf(nil, `{"record":"r%d"}`, w*each+n)}); err != nil {
					t.Error(err)
				}
			}
		})
	}
	done := make(chan struct{})
	go func() { deletes.Wait(); close(done) }()
	for reading := true; reading; {
		if _, err := store.Revision(owner); err != nil {
			t.Error(err)
		}
		select {
		case <-done:
			reading = false
		default:
		}
	}
	if out, err := s.ServeList(a, &pb.ListInput{List: []byte(`{"store":"record"}`)}); err != nil || string(out.GetList()) != `{"name":[]}` {
		t.Errorf("listed afterwards: %s %v", out.GetList(), err)
	}
}
