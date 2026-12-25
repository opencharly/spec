package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// TestBubblewrapIsAPodDriver: the driver is chosen for a pod only, and only by name (D-DRV-1).
func TestBubblewrapIsAPodDriver(t *testing.T) {
	v := compileShipped(t)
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

// DESIGN's named alternatives keep the Bubblewrap row under its owning subsystem.
func TestSelectedDriverNamedBubblewrapArm(t *testing.T) {
	root := compileShipped(t)
	path := cue.MakePath(cue.Def("SelectedDriverAlt"), cue.Str("pod"))
	arm := root.LookupPath(path)
	ctx := cuecontext.New()
	for _, tc := range []struct {
		name      string
		selection map[string]string
		accept    bool
	}{
		{"signed pod arm", map[string]string{"pod": "bubblewrap"}, true},
		{"wrong subsystem", map[string]string{"vm": "bubblewrap"}, false},
		{"unrelated field", map[string]string{"pod": "bubblewrap", "vm": "qemu"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := arm.Unify(ctx.Encode(tc.selection)).Validate(cue.Concrete(true))
			if (err == nil) != tc.accept {
				t.Fatalf("catalog pod arm accepted=%t want=%t: %v", err == nil, tc.accept, err)
			}
		})
	}
}
