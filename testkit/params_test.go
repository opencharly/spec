package testkit

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/opencharly/spec/schemaparams"
)

const paramsSchema = `#Thing: {
	name: string @go(Name)
	run_dir?: string @go(RunDir)
}
`

func writeSchema(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	schema := filepath.Join(dir, "schema")
	if err := os.MkdirAll(schema, 0o755); err != nil {
		t.Fatalf("mkdir schema: %v", err)
	}
	if err := os.WriteFile(filepath.Join(schema, "thing.cue"), []byte(paramsSchema), 0o644); err != nil {
		t.Fatalf("write schema: %v", err)
	}
	return schema
}

func committed(t *testing.T, schema string) string {
	t.Helper()
	out, err := schemaparams.Generate(schema, "params")
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	p := filepath.Join(t.TempDir(), "cue_types_gen.go")
	if err := os.WriteFile(p, out, 0o644); err != nil {
		t.Fatalf("write committed: %v", err)
	}
	return p
}

// recordingT captures Fatalf so a test can assert the helper's failing direction.
type recordingT struct {
	t      *testing.T
	failed bool
}

func (r *recordingT) Helper()                           {}
func (r *recordingT) TempDir() string                   { return r.t.TempDir() }
func (r *recordingT) Cleanup(f func())                  { r.t.Cleanup(f) }
func (r *recordingT) Fatalf(format string, args ...any) { r.failed = true; r.t.Logf(format, args...) }

func TestAssertParamsCurrentPassesOnTheCanonicalOutput(t *testing.T) {
	schema := writeSchema(t)
	p := committed(t, schema)
	r := &recordingT{t: t}
	AssertParamsCurrent(r, schema, "params", p)
	if r.failed {
		t.Fatal("the helper rejected the canonical pipeline's own output")
	}
}

func TestAssertParamsCurrentFailsOnAStaleProjection(t *testing.T) {
	schema := writeSchema(t)
	p := committed(t, schema)
	stale := []byte("package params\n\n// a different tool's output\ntype Thing struct{ Name string `json:\"name\"` }\n")
	if err := os.WriteFile(p, stale, 0o644); err != nil {
		t.Fatalf("write stale: %v", err)
	}
	r := &recordingT{t: t}
	AssertParamsCurrent(r, schema, "params", p)
	if !r.failed {
		t.Fatal("the helper accepted a projection that differs from the canonical output")
	}
}
