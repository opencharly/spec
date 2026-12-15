package schema_test

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

func TestDocumentNamesFollowDesign(t *testing.T) {
	schema := compileShipped(t)
	ctx := cuecontext.New()
	namespace := schema.LookupPath(cue.ParsePath("#Namespace"))
	topName := schema.LookupPath(cue.ParsePath("#TopName"))
	audit := schema.LookupPath(cue.ParsePath("#AuditAppendInput"))
	// Normative cases taken from DESIGN.cue at umbrella v2026.349.1040,
	// _directiveWord and the union of _kindWord and _deploymentKindWord.
	// Keep them independent of the product CUE tables.
	reserved := []string{
		"repo", "plugin", "import", "discover", "default", "driver", "resource", "local_install", "section", "port_range",
		"source", "os", "init", "builder", "harness", "pipeline", "skill", "hook", "marketplace", "doc",
		"pod", "vm", "kubernetes", "local", "agent", "volume",
		"check-probe", "check-foo-bar",
	}
	check := func(name string, want bool) {
		t.Helper()
		value := ctx.Encode(name)
		appendInput := ctx.Encode(map[string]any{"event": map[string]string{
			"at": "2026-12-15T00:00:00Z", "event": "mutate", "outcome": "ok",
			"identity": "operator", "namespace": name,
		}})
		cases := []struct {
			path  string
			value cue.Value
		}{
			{"#TopName", topName.Unify(value)},
			{"#Namespace", namespace.Unify(value)},
			{"#AuditAppendInput.event.namespace", audit.Unify(appendInput)},
		}
		for _, c := range cases {
			if err := c.value.Validate(cue.Concrete(true)); (err == nil) != want {
				t.Errorf("%s %q: want valid=%v, got %v", c.path, name, want, err)
			}
		}
	}
	for _, name := range reserved {
		check(name, false)
	}
	for _, name := range []string{"check", "driver-lab", "labs-pod", "example"} {
		check(name, true)
	}
}
