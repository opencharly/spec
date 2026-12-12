package deploy

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/opencharly/spec/spec"
)

// TestMergeDeployNodeMapsMergePerKey pins DESIGN §14.5 / D-DEF-3 for the overlay of a deploy node:
// a map field merges per key, so a key only one side names survives, a key both name takes the
// overlay's fields over the base's, and a map of scalar or opaque values replaces its entry per
// key. Each map-typed field of the node has a row; the first row pins a per-host `mount:` entry that
// supplies `type` and `host` while the project supplies `path`: the merged entry carries all three.
func TestMergeDeployNodeMapsMergePerKey(t *testing.T) {
	tests := []struct {
		name string
		dst  spec.DeployNode
		src  spec.DeployNode
		got  func(spec.DeployNode) any
		want any
	}{
		{
			name: "mount entry keeps the base path and takes the overlay placement",
			dst:  spec.DeployNode{Mount: map[string]spec.Mount{"vault": {Path: "/vault"}, "cache": {Path: "/cache"}}},
			src:  spec.DeployNode{Mount: map[string]spec.Mount{"vault": {Type: "bind", Host: "/srv/vault"}}},
			got:  func(n spec.DeployNode) any { return n.Mount },
			want: map[string]spec.Mount{
				"vault": {Path: "/vault", Type: "bind", Host: "/srv/vault"},
				"cache": {Path: "/cache"},
			},
		},
		{
			name: "mount overlay adds a key the base lacks",
			dst:  spec.DeployNode{Mount: map[string]spec.Mount{"vault": {Path: "/vault"}}},
			src:  spec.DeployNode{Mount: map[string]spec.Mount{"extra": {Path: "/extra", Type: "encrypted"}}},
			got:  func(n spec.DeployNode) any { return n.Mount },
			want: map[string]spec.Mount{"vault": {Path: "/vault"}, "extra": {Path: "/extra", Type: "encrypted"}},
		},
		{
			name: "publish entry keeps the base address and takes the overlay address",
			dst:  spec.DeployNode{Publish: map[string]spec.Publication{"web": {Address: "127.0.0.1"}, "api": {Address: "127.0.0.1"}}},
			src:  spec.DeployNode{Publish: map[string]spec.Publication{"web": {Address: "0.0.0.0"}}},
			got:  func(n spec.DeployNode) any { return n.Publish },
			want: map[string]spec.Publication{"web": {Address: "0.0.0.0"}, "api": {Address: "127.0.0.1"}},
		},
		{
			name: "publication record entry merges per key",
			dst:  spec.DeployNode{Publication: map[string]spec.PublicationRecord{"web": {Address: "127.0.0.1", Port: 8080, Mode: "pinned"}}},
			src:  spec.DeployNode{Publication: map[string]spec.PublicationRecord{"web": {Port: 9090}, "api": {Port: 7000}}},
			got:  func(n spec.DeployNode) any { return n.Publication },
			want: map[string]spec.PublicationRecord{"web": {Address: "127.0.0.1", Port: 9090, Mode: "pinned"}, "api": {Port: 7000}},
		},
		{
			name: "env replaces the entry per key and keeps the others",
			dst:  spec.DeployNode{Env: map[string]string{"A": "1", "B": "2"}},
			src:  spec.DeployNode{Env: map[string]string{"B": "3", "C": "4"}},
			got:  func(n spec.DeployNode) any { return n.Env },
			want: map[string]string{"A": "1", "B": "3", "C": "4"},
		},
		{
			name: "sidecar replaces the opaque entry per key and keeps the others",
			dst:  spec.DeployNode{Sidecar: map[string]spec.RawBody{"one": json.RawMessage(`{"a":1}`), "two": json.RawMessage(`{"b":2}`)}},
			src:  spec.DeployNode{Sidecar: map[string]spec.RawBody{"two": json.RawMessage(`{"c":3}`)}},
			got:  func(n spec.DeployNode) any { return n.Sidecar },
			want: map[string]spec.RawBody{"one": json.RawMessage(`{"a":1}`), "two": json.RawMessage(`{"c":3}`)},
		},
		{
			name: "an absent base map takes the overlay map",
			dst:  spec.DeployNode{},
			src:  spec.DeployNode{Env: map[string]string{"A": "1"}},
			got:  func(n spec.DeployNode) any { return n.Env },
			want: map[string]string{"A": "1"},
		},
		{
			name: "an absent overlay map keeps the base map",
			dst:  spec.DeployNode{Env: map[string]string{"A": "1"}},
			src:  spec.DeployNode{},
			got:  func(n spec.DeployNode) any { return n.Env },
			want: map[string]string{"A": "1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.got(MergeDeployNode(tt.dst, tt.src))
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("merged = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestMergeDeployNodeDoesNotMutateInputs pins that the per-key merge builds a new map: the base
// node a caller keeps reading is unchanged after the overlay.
func TestMergeDeployNodeDoesNotMutateInputs(t *testing.T) {
	dst := spec.DeployNode{Mount: map[string]spec.Mount{"vault": {Path: "/vault"}}}
	src := spec.DeployNode{Mount: map[string]spec.Mount{"vault": {Type: "bind"}, "extra": {Path: "/extra"}}}
	_ = MergeDeployNode(dst, src)
	if want := (map[string]spec.Mount{"vault": {Path: "/vault"}}); !reflect.DeepEqual(dst.Mount, want) {
		t.Fatalf("base mutated: %+v, want %+v", dst.Mount, want)
	}
	if want := (map[string]spec.Mount{"vault": {Type: "bind"}, "extra": {Path: "/extra"}}); !reflect.DeepEqual(src.Mount, want) {
		t.Fatalf("overlay mutated: %+v, want %+v", src.Mount, want)
	}
}
