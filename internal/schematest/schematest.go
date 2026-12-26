// Package schematest gives the tests of this module the schema a document is held to: the shipped
// schema with a shape in the place of each placeholder (D-SCH-12). Core composes those shapes from
// the plugins of the scope; here they come from the tables this module ships.
package schematest

import (
	"sync"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
)

// Shapes is the composed form of each placeholder. #InnerCandyName is any #Name here: the words core
// excludes are the kinds and the fields of a candy, which their plugins declare.
const Shapes = `
#Need: {for t, c in _capability if c.need != _|_ {
	(t)?: {[c.key]: {c.need..., if c.lease {#LeaseFields...}}}
}}
#Use: {for t, c in _capability if c.use != _|_ {
	(t)?: {[c.key]: {c.use..., if c.lease {#LeaseFields...}}}
}}
#Provide:        {for t, c in _capability if c.provide != _|_ {(t)?: {[c.key]: c.provide}}}
#Step:           or([for _, a in #StepAlt {a}])
#LabelStep:      or([for _, a in #LabelStepAlt {a}])
#DeploymentStep: or([for _, a in #DeploymentStepAlt {a}])
_buildManagerWord: [for w, r in _manager if r.time == "build" {w}]
#BuildManager:   or(_buildManagerWord)
#PackageManager: or(_packageManagerWord)
#DriverWord:     or(_driverWord)
#InnerCandyName: #Name
`

// Each schema compiles once per test binary: compiling takes most of the time of a test that only
// reads it, and a cue.Value is immutable, so every test can have the same one.
var (
	composed = sync.OnceValues(func() (cue.Value, error) { return compile(composedSource) })
	shipped  = sync.OnceValues(func() (cue.Value, error) { return compile(shippedSource) })
)

func compile(source func() (string, error)) (cue.Value, error) {
	src, err := source()
	if err != nil {
		return cue.Value{}, err
	}
	v := cuecontext.New().CompileString(src)
	return v, v.Err()
}

func shippedSource() (string, error) {
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	return src, err
}

func composedSource() (string, error) {
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", func(name string) bool { return name == "placeholder.cue" })
	return src + Shapes, err
}

// Source returns the text Compile compiles, for a test that adds to it.
func Source(t testing.TB) string {
	t.Helper()
	src, err := composedSource()
	if err != nil {
		t.Fatalf("concatenating the shipped schema: %v", err)
	}
	return src
}

// Compile returns the shipped schema with Shapes in the place of the placeholder file.
func Compile(t testing.TB) cue.Value {
	t.Helper()
	v, err := composed()
	if err != nil {
		t.Fatalf("the composed schema does not compile: %v", err)
	}
	return v
}

// Shipped returns the shipped schema as it is, with its placeholders.
func Shipped(t testing.TB) cue.Value {
	t.Helper()
	v, err := shipped()
	if err != nil {
		t.Fatalf("the shipped schema does not compile: %v", err)
	}
	return v
}
