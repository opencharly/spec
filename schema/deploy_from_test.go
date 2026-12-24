package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/internal/schematest"
)

// deployFrom compiles the shipped schema and unifies #Deploy with the given
// from: literal, returning whether it satisfies the schema.
func deployFrom(t *testing.T, from string) error {
	t.Helper()
	v := schematest.Shipped(t)
	ctx := cuecontext.New()
	def := v.LookupPath(cue.ParsePath("#Deploy"))
	if !def.Exists() {
		t.Fatal("#Deploy is not defined in the shipped schema")
	}
	unified := def.Unify(ctx.CompileString("from: " + from))
	if unified.Err() != nil {
		return unified.Err()
	}
	return unified.Validate(cue.Concrete(false))
}

// The namespace-qualified from: form (ns.entity — a git-linked import ref) is
// the canonical reference-resolution surface's counterpart (loaderkit
// ResolveEntityRef, sdk #246): a bed in one repo may clone a golden from an
// imported namespace. This literal is the eval-omarchy X3 spike's ref.
func TestDeployFromAcceptsNamespaceQualifiedRef(t *testing.T) {
	if err := deployFrom(t, `"omarchy.check-charly-omarchy-vm:golden"`); err != nil {
		t.Fatalf("namespace-qualified from: ref rejected: %v", err)
	}
}

// The local NAME:TAG spelling stays legal (the loader splits the last colon
// into from + from_snapshot).
func TestDeployFromAcceptsLocalNameTag(t *testing.T) {
	if err := deployFrom(t, `"check-omarchy-eval-base-inst:golden"`); err != nil {
		t.Fatalf("local NAME:TAG from: ref rejected: %v", err)
	}
}

// A malformed ref (double dot, leading dot) must still be rejected.
func TestDeployFromRejectsMalformedRef(t *testing.T) {
	for _, bad := range []string{`"omarchy..check-charly-omarchy-vm"`, `".omarchy-vm"`, `"omarchy.check-charly-omarchy-vm:"`} {
		if err := deployFrom(t, bad); err == nil {
			t.Fatalf("malformed from: ref %s accepted", bad)
		}
	}
}
