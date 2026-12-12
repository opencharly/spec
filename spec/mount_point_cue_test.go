package spec

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// TestMountPointShape exercises the D-VOL-1 authored shape through the same concatenation the
// runtime ships (loadVmSchema compiles `schema/`, R3's one concatenation contract). A mount
// point carries `path` (absolute, or `~/` for the box user's home, D-SCH-7), an optional closed
// `lease` vocabulary, and an optional
// `writable`; it never carries `sharing` — that is the deployment's (D-VOL-2).
func TestMountPointShape(t *testing.T) {
	schema := loadVmSchema(t)
	def := schema.LookupPath(cue.ParsePath("#MountPoint"))
	if err := def.Err(); err != nil {
		t.Fatalf("look up #MountPoint: %v", err)
	}
	ctx := cuecontext.New()

	for _, tc := range []struct {
		name   string
		point  string
		reject bool
	}{
		{"path only", `{path: "/data"}`, false},
		{"path, lease and writable", `{path: "/data", lease: "exclusive", writable: false}`, false},
		{"lease shared", `{path: "/data", lease: "shared"}`, false},
		{"an unknown lease is refused", `{path: "/data", lease: "sole"}`, true},
		{"sharing is not a mount-point field", `{path: "/data", sharing: "shared"}`, true},
		{"a relative path is refused", `{path: "data"}`, true},
		{"a path in the box user's home", `{path: "~/.valkey"}`, false},
		{"a variable in the path is refused", `{path: "$HOME/.valkey"}`, true},
		{"a bare tilde user is refused", `{path: "~user/.valkey"}`, true},
		{"path is required", `{lease: "shared"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := def.Unify(ctx.CompileString(tc.point))
			err := v.Validate(cue.Concrete(true))
			if tc.reject && err == nil {
				t.Fatalf("%s: accepted, want a refusal", tc.point)
			}
			if !tc.reject && err != nil {
				t.Fatalf("%s: refused with %v, want acceptance", tc.point, err)
			}
		})
	}
}

// TestMountPointLeaseDefaultsToExclusive pins DESIGN.cue's default: an authored mount point with
// no `lease` resolves to `exclusive`, one writer, unless the box declares concurrent writers safe
// (D-VOL-6) — the case that fails if the `*"exclusive"` marker is removed or changed.
func TestMountPointLeaseDefaultsToExclusive(t *testing.T) {
	schema := loadVmSchema(t)
	def := schema.LookupPath(cue.ParsePath("#MountPoint"))
	if err := def.Err(); err != nil {
		t.Fatalf("look up #MountPoint: %v", err)
	}
	v := def.Unify(cuecontext.New().CompileString(`{path: "/data"}`))
	if err := v.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	lease := v.LookupPath(cue.ParsePath("lease"))
	if err := lease.Err(); err != nil {
		t.Fatalf("no lease value: %v", err)
	}
	got, err := lease.String()
	if err != nil {
		t.Fatalf("lease is not a concrete string (a removed default shows here): %v", err)
	}
	if got != "exclusive" {
		t.Fatalf("lease default = %q, want \"exclusive\" (DESIGN.cue:477)", got)
	}
}

// TestCandyMountFieldIsTheOnlyVolumeShape pins the cutover's field: a candy has `mount` and no
// longer has `volume` (D-VOL-1 retires the candy-named volume; the deployment names it,
// D-VOL-2).
func TestCandyMountFieldIsTheOnlyVolumeShape(t *testing.T) {
	schema := loadVmSchema(t)
	candy := schema.LookupPath(cue.ParsePath("#Candy"))
	if err := candy.Err(); err != nil {
		t.Fatalf("look up #Candy: %v", err)
	}
	ctx := cuecontext.New()
	if err := candy.Unify(ctx.CompileString(`{description: "a candy", mount: {data: {path: "/data"}}}`)).Validate(); err != nil {
		t.Fatalf("a candy with a mount map is refused: %v", err)
	}
	if err := candy.Unify(ctx.CompileString(`{description: "a candy", volume: [{name: "workspace", path: "/workspace"}]}`)).Validate(); err == nil {
		t.Fatal("a candy with the retired volume: list was accepted — the cutover did not close the shape")
	}
}

// TestVolumeFieldsDefaults pins the volume node's defaults (D-VOL-3, D-VOL-6): a node that writes
// no `type` resolves to `bind`, and a node that writes no `lease` carries none, because a node's
// lease only tightens what its mount points declare. Each case fails if its default is changed.
func TestVolumeFieldsDefaults(t *testing.T) {
	schema := loadVmSchema(t)
	def := schema.LookupPath(cue.ParsePath("#VolumeFields"))
	if err := def.Err(); err != nil {
		t.Fatalf("look up #VolumeFields: %v", err)
	}
	v := def.Unify(cuecontext.New().CompileString(`{}`))
	if err := v.Validate(cue.Concrete(true)); err != nil {
		t.Fatalf("validate an empty volume node: %v", err)
	}
	typ, err := v.LookupPath(cue.ParsePath("type")).String()
	if err != nil {
		t.Fatalf("type is not a concrete string (a removed default shows here): %v", err)
	}
	if typ != "bind" {
		t.Fatalf("type default = %q, want \"bind\" (DESIGN.cue #VolumeFields)", typ)
	}
	if lease := v.LookupPath(cue.ParsePath("lease")); lease.Exists() {
		if s, err := lease.String(); err == nil {
			t.Fatalf("lease resolves to %q on a node that writes none; want no lease (D-VOL-6)", s)
		}
	}
	for _, tc := range []struct {
		node   string
		reject bool
	}{
		{`{lease: "exclusive"}`, false},
		{`{lease: "shared"}`, false},
		{`{lease: "sole"}`, true},
	} {
		err := def.Unify(cuecontext.New().CompileString(tc.node)).Validate(cue.Concrete(true))
		if (err != nil) != tc.reject {
			t.Errorf("%s: reject=%v, err=%v", tc.node, tc.reject, err)
		}
	}
}
