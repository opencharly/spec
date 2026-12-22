package schema_test

import (
	"testing"

	"cuelang.org/go/cue"

	"github.com/opencharly/spec/internal/schematest"
)

// compileShipped returns the shipped schema a document is held to, with a shape for each placeholder.
func compileShipped(t *testing.T) cue.Value {
	t.Helper()
	return schematest.Compile(t)
}
