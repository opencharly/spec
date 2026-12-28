package climodel

import (
	"encoding/json"
	"testing"

	"github.com/opencharly/spec/spec"
)

func TestSelectedDriverContract(t *testing.T) {
	for _, tc := range []struct {
		name, wire string
		accept     bool
	}{
		{"native_pod", `{"pod":"docker"}`, true},
		{"other_pod", `{"pod":"containerd"}`, true},
		{"vm_row", `{"vm":"qemu"}`, true},
		{"cluster_row", `{"kubernetes":"kind"}`, true},
		{"wrong_driver", `{"pod":"qemu"}`, false},
		{"wrong_subsystem", `{"vm":"docker"}`, false},
		{"multiple_selection", `{"pod":"docker","vm":"qemu"}`, false},
		{"unknown_subsystem", `{"engine":"docker"}`, false},
		{"stray_field", `{"pod":"docker","engine":"docker"}`, false},
		{"empty", `{}`, false},
		{"null", `null`, false},
		{"scalar", `"docker"`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var selected spec.SelectedDriver
			err := DecodeGeneratedJSON("#SelectedDriver", []byte(tc.wire), &selected)
			if (err == nil) != tc.accept {
				t.Fatalf("selected driver accepted=%t want=%t: %v", err == nil, tc.accept, err)
			}
			if tc.accept {
				wire, err := json.Marshal(selected)
				if err != nil || string(wire) != tc.wire {
					t.Fatalf("selection changed on round trip: wire=%s err=%v", wire, err)
				}
			}
			t.Logf("accepted=%t", err == nil)
		})
	}
}
