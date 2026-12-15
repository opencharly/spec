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
		{"native_pod", `{"pod":"bubblewrap"}`, true},
		{"other_pod", `{"pod":"containerd"}`, true},
		{"vm_row", `{"vm":"qemu"}`, true},
		{"cluster_row", `{"kubernetes":"kind"}`, true},
		{"wrong_driver", `{"pod":"qemu"}`, false},
		{"wrong_subsystem", `{"vm":"bubblewrap"}`, false},
		{"multiple_selection", `{"pod":"bubblewrap","vm":"qemu"}`, false},
		{"unknown_subsystem", `{"engine":"bubblewrap"}`, false},
		{"stray_field", `{"pod":"bubblewrap","engine":"bubblewrap"}`, false},
		{"empty", `{}`, false},
		{"null", `null`, false},
		{"scalar", `"bubblewrap"`, false},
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
