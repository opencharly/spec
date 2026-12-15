package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// D-DRV-1: the selector is closed to each subsystem's own driver rows
// and defaults to the subsystem row's choice without an override.
func TestDriverSelector(t *testing.T) {
	def := compileShipped(t).LookupPath(cue.ParsePath("#Driver"))
	if err := def.Err(); err != nil {
		t.Fatal(err)
	}
	ctx := cuecontext.New()
	for _, tc := range []struct {
		name, input, pod, vm string
	}{
		{"defaults", "{}", "podman", "libvirt"},
		{"pod override", `{pod: "bubblewrap"}`, "bubblewrap", "libvirt"},
		{"independent overrides", `{pod: "containerd", vm: "qemu"}`, "containerd", "qemu"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := def.Unify(ctx.CompileString(tc.input))
			if err := v.Validate(cue.Concrete(true)); err != nil {
				t.Fatal(err)
			}
			for field, want := range map[string]string{"pod": tc.pod, "vm": tc.vm} {
				got, err := v.LookupPath(cue.MakePath(cue.Str(field))).String()
				if err != nil || got != want {
					t.Errorf("#Driver.%s = %q (%v), want %q", field, got, err, want)
				}
			}
		})
	}
	for _, tc := range []struct{ name, input string }{
		{"cross-subsystem", `{vm: "bubblewrap"}`},
		{"unregistered driver", `{pod: "imaginary"}`},
		{"unregistered subsystem", `{frob: "podman"}`},
		{"non-map selector", `"bubblewrap"`},
		{"non-scalar entry", `{pod: ["bubblewrap"]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := def.Unify(ctx.CompileString(tc.input)).Validate(cue.Concrete(true)); err == nil {
				t.Errorf("#Driver accepted %s", tc.input)
			}
		})
	}
}

// Every declared subsystem has its default in the generated selector. Keep
// this table-driven so it also checks any subsystem added after this test.
func TestDriverSelectorDefaultsFromEverySubsystem(t *testing.T) {
	v := compileShipped(t)
	defaults := v.LookupPath(cue.MakePath(cue.Hid("_subsystemDefault", "_")))
	fields, err := defaults.Fields()
	if err != nil {
		t.Fatal(err)
	}
	selector := v.LookupPath(cue.ParsePath("#Driver"))
	if err := selector.Validate(cue.Concrete(true)); err != nil {
		t.Fatal(err)
	}
	count := 0
	for fields.Next() {
		count++
		key := fields.Selector()
		want, err := fields.Value().String()
		if err != nil {
			t.Fatalf("table default for %s: %v", key, err)
		}
		got, err := selector.LookupPath(cue.MakePath(key)).String()
		if err != nil || got != want {
			t.Errorf("#Driver.%s = %q (%v), want table default %q", key, got, err, want)
		}
	}
	if count == 0 {
		t.Fatal("no subsystem defaults found")
	}
}
