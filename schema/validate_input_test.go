package schema_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/opencharly/spec/spec"
)

// TestValidateInputIsDesigns pins DESIGN.cue's #ValidateInput and #KindNode (D-ROLE-8): the input of
// a kind's `validate`, the node with its references as names and what the kind's rules over the whole
// load need.
func TestValidateInputIsDesigns(t *testing.T) {
	const node = `{identity: "deploy-skill", body: {family: "core"}, reference: {}`
	// other is one entry of `node` with one of its fields replaced; an empty value leaves the field out.
	other := func(field, value string) string {
		var doc strings.Builder
		doc.WriteString(node + `, repo_root: "/srv/demo", node: {"distro.fedora": {`)
		for _, f := range [][2]string{{"identity", `"fedora"`}, {"kind", `"source"`}, {"body", `{}`}, {"reference", `{}`}} {
			if f[0] == field {
				f[1] = value
			}
			if f[1] != "" {
				doc.WriteString(f[0] + ": " + f[1] + ", ")
			}
		}
		if field == "image_registry" || field == "digest" || field == "repo_root" {
			doc.WriteString(field + ": " + value)
		}
		return doc.String() + `}}, stack: {}}`
	}
	// own is an input whose node has these references.
	own := func(reference string) string {
		return `{identity: "base", body: {}, reference: ` + reference + `, repo_root: "/srv/demo", node: {}, stack: {}}`
	}
	t.Run("the nodes of other kinds and of other documents are accepted", func(t *testing.T) {
		doc := node + `, repo_root: "/srv/demo", node: {
			"app":           {identity: "app", kind: "candy", body: {from: "distro.fedora"}, reference: {"distro.fedora": "distro.fedora"}, image_registry: "registry.example/demo"}
			"distro.fedora": {identity: "fedora", kind: "source", body: {os: "fedora-43"}, reference: {"fedora-43": "distro.fedora-43"}}
		}, stack: {"web": ["app", "db"]}}`
		if err := inputDoc(t, "#ValidateInput", doc); err != nil {
			t.Fatalf("a valid validate input is refused: %v", err)
		}
	})
	t.Run("a repository whose directory has a dollar sign in its name is accepted", func(t *testing.T) {
		if err := inputDoc(t, "#ValidateInput", node+`, repo_root: "/srv/c$d", node: {}, stack: {}}`); err != nil {
			t.Fatalf("a literal repository root is refused: %v", err)
		}
	})
	t.Run("a reference of the node has the name of the node it links to", func(t *testing.T) {
		if err := inputDoc(t, "#ValidateInput", own(`{"fedora-43": "distro.fedora-43"}`)); err != nil {
			t.Fatalf("a linked reference is refused: %v", err)
		}
	})
	t.Run("a load with no other node and no stack names them, as none", func(t *testing.T) {
		if err := inputDoc(t, "#ValidateInput", node+`, repo_root: "/srv/demo", node: {}, stack: {}}`); err != nil {
			t.Fatalf("an input with no other nodes is refused: %v", err)
		}
	})
	refused := map[string]string{
		"no repository root":                         node + `, node: {}, stack: {}}`,
		"no node map":                                node + `, repo_root: "/srv/demo", stack: {}}`,
		"no stack map":                               node + `, repo_root: "/srv/demo", node: {}}`,
		"a relative repository root":                 node + `, repo_root: "srv/demo", node: {}, stack: {}}`,
		"another node without its identity":          other("identity", ""),
		"another node without its kind":              other("kind", ""),
		"another node without its body":              other("body", ""),
		"another node without its references":        other("reference", ""),
		"the directory of another skill":             strings.Replace(other("repo_root", `"/srv/distro"`), `"source"`, `"skill"`, 1),
		"the directory of another source":            other("repo_root", `"/srv/distro"`),
		"an own reference with a resolved value":     own(`{"fedora-43": {kind: "os", digest: "` + digestA + `", value: {}}}`),
		"an own reference to what is not a name":     own(`{"fedora-43": "Fedora"}`),
		"no references":                              `{identity: "base", body: {}, repo_root: "/srv/demo", node: {}, stack: {}}`,
		"a reference to what is not a name":          other("reference", `{"fedora-43": "Fedora"}`),
		"a reference with the value of its node":     other("reference", `{"fedora-43": {kind: "os", digest: "sha256:00", value: {}}}`),
		"a registry that is none":                    other("image_registry", `"https://registry.example"`),
		"a resolved value on another node":           other("digest", `"sha256:00"`),
		"another node whose name is not a reference": node + `, repo_root: "/srv/demo", node: {"O": {identity: "o", kind: "candy", body: {}, reference: {}}}, stack: {}}`,
		"a stack candy that is not a ref":            node + `, repo_root: "/srv/demo", node: {}, stack: {"web": ["Deploy"]}}`,
		"a stack whose candies are not a list":       node + `, repo_root: "/srv/demo", node: {}, stack: {"web": "deploy"}}`,
		"a field DESIGN does not write":              node + `, repo_root: "/srv/demo", node: {}, stack: {}, venue: {}}`,
		"no identity":                                `{body: {}, reference: {}, repo_root: "/srv/demo", node: {}, stack: {}}`,
	}
	for name, doc := range refused {
		t.Run("refused: "+name, func(t *testing.T) {
			if err := inputDoc(t, "#ValidateInput", doc); err == nil {
				t.Fatalf("%s is accepted", name)
			}
		})
	}

	t.Run("the generated type's own encoding is accepted and carries the six wire keys", func(t *testing.T) {
		raw, err := json.Marshal(spec.ValidateInput{
			Identity:  "deploy-skill",
			Body:      spec.Opaque{"family": "core"},
			Reference: map[string]spec.Ref{},
			Repo_root: "/srv/demo",
			Node: map[string]spec.KindNode{"distro.fedora": {
				Identity: "fedora", Kind: "source", Body: spec.Opaque{"os": "fedora-43"},
				Reference: map[string]spec.Ref{"fedora-43": "distro.fedora-43"},
			}},
			Stack: map[string][]spec.Ref{"web": {"deploy"}},
		})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		var got map[string]json.RawMessage
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		for _, k := range []string{"identity", "body", "reference", "repo_root", "node", "stack"} {
			if got[k] == nil {
				t.Fatalf("ValidateInput on the wire = %s, missing %q", raw, k)
			}
		}
		if len(got) != 6 {
			t.Fatalf("ValidateInput on the wire = %s, want exactly six keys", raw)
		}
		if err := inputDoc(t, "#ValidateInput", string(raw)); err != nil {
			t.Fatalf("the generated type's own encoding is refused by #ValidateInput: %v", err)
		}
	})
}
