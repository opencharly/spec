package testkit

import (
	"bytes"
	"os"

	"github.com/opencharly/spec/schemaparams"
)

// AssertParamsCurrent fails the test unless the committed projection at committedPath
// is exactly what schemaDir generates, and unless a second generation is byte-identical.
//
// It is the ONE home of the plugin repos' params gate (plugin-pipeline, plugin-task,
// plugin-lobster): the projection is generated, so the committed file must be the
// canonical pipeline's own output — never a hand edit, and never a different tool's
// output. A CI step that compares with `cue exp gengotypes` cannot see the
// tag-normalization pass (spec/schemaretag) and passes a file the canonical pipeline
// would not produce; this assertion is the gate that sees it.
func AssertParamsCurrent(t TestingT, schemaDir, pkg, committedPath string) {
	t.Helper()
	committed, err := os.ReadFile(committedPath)
	if err != nil {
		t.Fatalf("reading the committed params %s: %v", committedPath, err)
	}
	first, err := schemaparams.Generate(schemaDir, pkg)
	if err != nil {
		t.Fatalf("regenerating %s from %s/: %v", committedPath, schemaDir, err)
	}
	if !bytes.Equal(first, committed) {
		t.Fatalf("%s is STALE: it differs from what %s generates — regenerate it with `charly candy params <name>` and commit the result (the file is generated, never hand-edited)", committedPath, schemaDir)
	}
	second, err := schemaparams.Generate(schemaDir, pkg)
	if err != nil {
		t.Fatalf("second regeneration from %s/: %v", schemaDir, err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("the schema→params pipeline is NOT reproducible: two runs of schemaparams.Generate on %s/ differ", schemaDir)
	}
}
