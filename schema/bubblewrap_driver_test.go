package schema_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"cuelang.org/go/cue"
)

// DESIGN §17.6 and D-DRV-1–3 admit only the image-backed pod row and these
// three venue accesses. Exact keys also prove it declares no grant or capture.
func TestBubblewrapDriverMatchesDesign(t *testing.T) {
	v := compileShipped(t)
	got, err := v.LookupPath(cue.MakePath(cue.Hid("_driver", "_"), cue.Str("bubblewrap"))).MarshalJSON()
	if err != nil {
		t.Fatalf("bubblewrap driver: %v", err)
	}
	var row, want map[string]any
	if err := json.Unmarshal(got, &row); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"subsystem":"pod","form":["image"],"access":["exec","log","console"],"tool":"bwrap"}`), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(row, want) {
		t.Fatalf("bubblewrap driver = %s; want DESIGN row %v", got, want)
	}
	inDrivers := func(subsystem string) bool {
		list, err := v.LookupPath(cue.MakePath(cue.Hid("_subsystemDriver", "_"), cue.Str(subsystem))).List()
		if err != nil {
			t.Fatalf("driver choices for %s: %v", subsystem, err)
		}
		for list.Next() {
			name, err := list.Value().String()
			if err != nil {
				t.Fatalf("driver choice for %s: %v", subsystem, err)
			}
			if name == "bubblewrap" {
				return true
			}
		}
		return false
	}
	if !inDrivers("pod") || inDrivers("vm") {
		t.Fatal("Bubblewrap must be selectable only under pod, not vm")
	}
	if got, err := v.LookupPath(cue.MakePath(cue.Hid("_subsystemDefault", "_"), cue.Str("pod"))).String(); err != nil || got != "podman" {
		t.Fatalf("pod default = %q (%v); want podman", got, err)
	}
}
