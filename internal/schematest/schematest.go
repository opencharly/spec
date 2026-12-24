// Package schematest gives the tests of this module the schema a document is held to: the shipped
// schema with a shape in the place of each placeholder (D-SCH-12). Core composes those shapes from
// the plugins of the scope; here they come from the tables this module ships.
package schematest

import (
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

// Source returns the shipped schema with Shapes in the place of the placeholder file.
func Source(t testing.TB) string {
	t.Helper()
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", func(name string) bool { return name == "placeholder.cue" })
	if err != nil {
		t.Fatalf("concatenating the shipped schema: %v", err)
	}
	return src + Shapes
}

// Compile compiles Source.
func Compile(t testing.TB) cue.Value {
	t.Helper()
	v := cuecontext.New().CompileString(Source(t))
	if v.Err() != nil {
		t.Fatalf("the composed schema does not compile: %v", v.Err())
	}
	return v
}
