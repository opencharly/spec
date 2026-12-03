package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
)

// boxDefaultsDoc compiles the shipped schema and unifies #Box (the authored box
// shape) with the given document, returning the error (nil when the
// document satisfies the def). Same concat the runtime and `charly task cue-gen`
// use, so this exercises the schema as it ships.
func boxDefaultsDoc(t *testing.T, doc string) error {
	t.Helper()
	schemaSrc, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatalf("concatenating the shipped schema: %v", err)
	}
	ctx := cuecontext.New()
	v := ctx.CompileString(schemaSrc)
	if v.Err() != nil {
		t.Fatalf("the shipped schema does not compile: %v", v.Err())
	}
	def := v.LookupPath(cue.ParsePath("#Box"))
	if !def.Exists() {
		t.Fatal("#Box is not defined in the shipped schema")
	}
	unified := def.Unify(ctx.CompileString(doc))
	if err := unified.Err(); err != nil {
		return err
	}
	return unified.Validate(cue.Concrete(false))
}

// POSITIVE CONTROL — it must run and pass, or the negative arms below would pass
// vacuously (a def that failed to load would reject everything).
func TestBoxAcceptsItsOwnFields(t *testing.T) {
	if err := boxDefaultsDoc(t, `{tag: "auto", platform: ["linux/amd64"]}`); err != nil {
		t.Fatalf("a box's own fields were rejected: %v", err)
	}
}

// The build tunables and retention left #Box with the `defaults:` block: how a machine builds
// is its local document's section (DESIGN D-STORE-15, D-STORE-16), never a box's field. This test
// FAILS on the unmodified tree, where #Box declared every one of them.
func TestBoxRejectsMachineTunables(t *testing.T) {
	for _, doc := range []string{
		`{jobs: 4}`, `{stage_parallelism: 4}`, `{stage_parallelism_cap: 8}`, `{context_ignore: [".git"]}`,
		`{cache: "image"}`, `{keep_images: 3}`, `{keep_check_runs: 3}`, `{buildkit: {}}`,
	} {
		if err := boxDefaultsDoc(t, doc); err == nil {
			t.Errorf("#Box %s must be rejected: the tunable is the local document's section, not a box field", doc)
		}
	}
}

// A box's own `registry:` has no DESIGN form: a box is published under its document's effective
// `default.image_registry`, and "Nothing else names where a box is published" (DESIGN D-CANDY-10).
// This test FAILS on the unmodified tree, where #Box declared `registry?:`.
func TestBoxRejectsItsOwnRegistry(t *testing.T) {
	if err := boxDefaultsDoc(t, `{registry: "ghcr.io/opencharly"}`); err == nil {
		t.Fatal("#Box {registry: ...} must be rejected: a box is published under default.image_registry (D-CANDY-10)")
	}
}

// The retired name is rejected by the closed def, so an authored config that still
// carries it fails loudly and points the reader at `charly migrate` (whose table
// entry renames it — the entry lands in plugin-migrate, in the leg that follows).
//
// This test FAILS without the rename: while `podman_jobs` was declared, this
// document unified cleanly.
func TestBoxRejectsRetiredPodmanJobs(t *testing.T) {
	if err := boxDefaultsDoc(t, `{podman_jobs: 4}`); err == nil {
		t.Fatal("the retired podman_jobs key must be rejected by the closed #Box def")
	}
	if err := boxDefaultsDoc(t, `{podman_jobs_cap: 8}`); err == nil {
		t.Fatal("the retired podman_jobs_cap key must be rejected by the closed #Box def")
	}
}
