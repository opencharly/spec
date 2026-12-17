package statestore

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type testContentBackend struct {
	values     map[string][]byte
	gets, puts int
}

func (b *testContentBackend) PutBlob(data []byte) (string, error) {
	b.puts++
	key := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	if _, ok := b.values[key]; !ok {
		b.values[key] = bytes.Clone(data)
	}
	return key, nil
}
func (b *testContentBackend) ReadBlob(digest string) ([]byte, error) {
	b.gets++
	data, ok := b.values[digest]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return data, nil
}

func TestHostContent(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	backing := &testContentBackend{values: map[string][]byte{}}
	host := store.WithContent(backing)
	for _, raw := range [][]byte{{}, {0, 255, 128, 10}} {
		key := fmt.Sprintf("sha256:%x", sha256.Sum256(raw))
		body, _ := json.Marshal(map[string]string{"content": base64.StdEncoding.EncodeToString(raw)})
		for i := 0; i < 2; i++ {
			out, err := host.ServePut(nil, &pb.PutInput{Put: body})
			var reply spec.PutOutput
			if err != nil || json.Unmarshal(out.GetPut(), &reply) != nil || string(reply.Digest) != key {
				t.Fatalf("put %s: %v %v", body, out, err)
			}
		}
		get := &pb.GetInput{Get: []byte(fmt.Sprintf(`{"content":%q}`, key))}
		out, err := host.ServeGet(nil, get)
		if err != nil || !bytes.Equal(out.GetGet(), body) {
			t.Fatalf("get %s: %v %v", body, out, err)
		}
		if out, err := store.ServeGet(nil, get); out != nil || status.Code(err) != codes.Unimplemented {
			t.Fatalf("backend-less host: %v %v", out, err)
		}
	}
	puts, gets := backing.puts, backing.gets
	for _, body := range []string{`{"content":null}`, `{"content":"AB=="}`, `{"content":"A"}`, `{"content":"","key":"name"}`, `{"content":"","record":{},"key":"name"}`, `{"content":"","bogus":true}`, `{"content":""} {}`} {
		if out, err := host.ServePut(nil, &pb.PutInput{Put: []byte(body)}); out != nil || status.Code(err) != codes.InvalidArgument {
			t.Errorf("bad put %s: %v %v", body, out, err)
		}
	}
	for _, body := range []string{`{"content":"sha256:` + strings.Repeat("a", 64) + `","config":null}`, `{"content":"not-a-digest"}`, `{"content":null,"config":{}}`, `{"content":null}`} {
		if out, err := host.ServeGet(nil, &pb.GetInput{Get: []byte(body)}); out != nil || status.Code(err) != codes.InvalidArgument {
			t.Errorf("bad get %s: %v %v", body, out, err)
		}
	}
	if backing.puts != puts || backing.gets != gets {
		t.Fatal("invalid shapes reached backend")
	}
	miss := `{"content":"sha256:` + strings.Repeat("a", 64) + `"}`
	if out, err := host.ServeGet(nil, &pb.GetInput{Get: []byte(miss)}); out != nil || status.Code(err) != codes.NotFound {
		t.Fatalf("missing content: %v %v", out, err)
	}
	t.Log("zero-byte and binary content, immutable re-put, missing digest, no backend effects for malformed shape and untouched backend-less host")
}
