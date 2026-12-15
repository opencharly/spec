package climodel_test

import (
	"testing"

	"github.com/opencharly/spec/climodel"
)

func TestResolveKeeperDriver(t *testing.T) {
	for _, tc := range []struct {
		name    string
		doc     map[string]any
		pod     string
		wantErr bool
	}{
		{name: "no override", doc: map[string]any{}, pod: "podman"},
		{name: "empty override", doc: map[string]any{"driver": map[string]any{}}, pod: "podman"},
		{name: "native override", doc: map[string]any{"driver": map[string]any{"pod": "bubblewrap"}}, pod: "bubblewrap"},
		{name: "null override", doc: map[string]any{"driver": nil}, wantErr: true},
		{name: "unrecognized driver", doc: map[string]any{"driver": map[string]any{"pod": "invented"}}, wantErr: true},
		{name: "driver of wrong subsystem", doc: map[string]any{"driver": map[string]any{"vm": "bubblewrap"}}, wantErr: true},
		{name: "non-document", doc: nil, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := climodel.ResolveKeeperDriver(tc.doc)
			if (err != nil) != tc.wantErr || got.Pod != tc.pod {
				t.Fatalf("Pod=%q err=%v; want Pod=%q error=%v", got.Pod, err, tc.pod, tc.wantErr)
			}
			if !tc.wantErr && got.Vm != "libvirt" {
				t.Fatalf("vm default changed: %q", got.Vm)
			}
		})
	}
}
