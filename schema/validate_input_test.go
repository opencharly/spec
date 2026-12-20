package schema_test

import (
	"encoding/json"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
	"github.com/opencharly/spec/spec"
)

// validateInputDoc unifies the shipped #ValidateInput with a document and returns the error, nil
// when the document satisfies the def.
func validateInputDoc(t *testing.T, doc string) error {
	t.Helper()
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatalf("concatenating the shipped schema: %v", err)
	}
	ctx := cuecontext.New()
	v := ctx.CompileString(src)
	if v.Err() != nil {
		t.Fatalf("the shipped schema does not compile: %v", v.Err())
	}
	def := v.LookupPath(cue.ParsePath("#ValidateInput"))
	if !def.Exists() {
		t.Fatal("#ValidateInput is not defined in the shipped schema")
	}
	u := def.Unify(ctx.CompileString(doc))
	if err := u.Err(); err != nil {
		return err
	}
	return u.Validate(cue.Concrete(true))
}

// TestValidateInputIsDesigns pins DESIGN.cue's #ValidateInput and #KindNode (D-ROLE-8): the input of
// a kind's `validate`, the node as #NodeInput has it and what the kind's rules over the whole load
// need.
func TestValidateInputIsDesigns(t *testing.T) {
	const node = `{identity: "deploy-skill", body: {family: "core"}, reference: {}`
	t.Run("a node with its repository root, its kinds' nodes and the stacks is accepted", func(t *testing.T) {
		doc := node + `, repo_root: "/srv/demo", kind_node: {"other-skill": {body: {family: "core"}, repo_root: "/srv/other"}}, stack: {"web": ["deploy", "db"]}}`
		if err := validateInputDoc(t, doc); err != nil {
			t.Fatalf("a valid validate input is refused: %v", err)
		}
	})
	t.Run("a load with no other node of the kind and no stack names them, as none", func(t *testing.T) {
		if err := validateInputDoc(t, node+`, repo_root: "/srv/demo", kind_node: {}, stack: {}}`); err != nil {
			t.Fatalf("an input with no other nodes is refused: %v", err)
		}
	})
	refused := map[string]string{
		"no repository root":                   node + `, kind_node: {}, stack: {}}`,
		"no kind_node map":                     node + `, repo_root: "/srv/demo", stack: {}}`,
		"no stack map":                         node + `, repo_root: "/srv/demo", kind_node: {}}`,
		"a relative repository root":           node + `, repo_root: "srv/demo", kind_node: {}, stack: {}}`,
		"a kind node without its root":         node + `, repo_root: "/srv/demo", kind_node: {"o": {body: {}}}, stack: {}}`,
		"a kind node without its body":         node + `, repo_root: "/srv/demo", kind_node: {"o": {repo_root: "/srv/o"}}, stack: {}}`,
		"a kind node key that is not a ref":    node + `, repo_root: "/srv/demo", kind_node: {"O": {body: {}, repo_root: "/srv/o"}}, stack: {}}`,
		"a stack candy that is not a ref":      node + `, repo_root: "/srv/demo", kind_node: {}, stack: {"web": ["Deploy"]}}`,
		"a stack whose candies are not a list": node + `, repo_root: "/srv/demo", kind_node: {}, stack: {"web": "deploy"}}`,
		"a resolved value on a kind node":      node + `, repo_root: "/srv/demo", kind_node: {"o": {body: {}, repo_root: "/srv/o", digest: "sha256:00"}}, stack: {}}`,
		"a field DESIGN does not write":        node + `, repo_root: "/srv/demo", kind_node: {}, stack: {}, venue: {}}`,
		"no identity":                          `{body: {}, reference: {}, repo_root: "/srv/demo", kind_node: {}, stack: {}}`,
	}
	for name, doc := range refused {
		t.Run("refused: "+name, func(t *testing.T) {
			if err := validateInputDoc(t, doc); err == nil {
				t.Fatalf("%s is accepted", name)
			}
		})
	}

	t.Run("the generated type's own encoding is accepted and carries the six wire keys", func(t *testing.T) {
		raw, err := json.Marshal(spec.ValidateInput{
			Identity:  "deploy-skill",
			Body:      spec.Opaque{"family": "core"},
			Reference: map[string]spec.Resolved{},
			Repo_root: "/srv/demo",
			Kind_node: map[string]spec.KindNode{"other-skill": {Body: spec.Opaque{"family": "core"}, Repo_root: "/srv/other"}},
			Stack:     map[string][]spec.Ref{"web": {"deploy"}},
		})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		var got map[string]json.RawMessage
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		for _, k := range []string{"identity", "body", "reference", "repo_root", "kind_node", "stack"} {
			if got[k] == nil {
				t.Fatalf("ValidateInput on the wire = %s, missing %q", raw, k)
			}
		}
		if len(got) != 6 {
			t.Fatalf("ValidateInput on the wire = %s, want exactly six keys", raw)
		}
		if err := validateInputDoc(t, string(raw)); err != nil {
			t.Fatalf("the generated type's own encoding is refused by #ValidateInput: %v", err)
		}
	})
}
