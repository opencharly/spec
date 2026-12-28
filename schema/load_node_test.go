package schema_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"cuelang.org/go/cue"

	"github.com/opencharly/spec/spec"
)

// D-PROTO-21: a node of the load has what a rule sees of it, the digest of each file it names, and where its project is from.
func TestLoadNodeIsAKindNodeWithItsFiles(t *testing.T) {
	const node = `identity: "deploy", kind: "skill", body: {location: "s/SKILL.md"}, reference: {}`
	const from = `, repo: "opencharly/layer-cue"`
	digest := `"sha256:` + strings.Repeat("a", 64) + `"`
	for doc, accepted := range map[string]bool{
		`{` + node + from + `, file: {"s/SKILL.md": ` + digest + `, "s/references/a.md": ` + digest + `}}`: true,
		`{` + node + from + `, file: {}}`:                                         true,
		`{` + node + from + `, rev: "` + strings.Repeat("a", 40) + `", file: {}}`: true,
		`{` + node + from + `, rev: "v2026.361.612", file: {}}`:                   false, // a tag, which can name another commit tomorrow
		`{` + node + from + `, rev: "", file: {}}`:                                false, // a project without a rev has no field
		`{` + node + `, file: {}}`:                                                false, // no repository
		`{` + node + `, repo: "layer-cue", file: {}}`:                             false,
		`{` + node + from + `}`:                                                   false, // no file
		`{` + node + from + `, file: {"s/SKILL.md": "aGVsbG8="}}`:                 false, // a content where its digest belongs
		`{` + node + from + `, file: {"../SKILL.md": ` + digest + `}}`:            false,
		`{` + node + from + `, file: {"/etc/issue": ` + digest + `}}`:             false,
		`{` + node + from + `, file: {}, repo_root: "/srv/x"}`:                    false, // no plugin gets the directory of an import
	} {
		if err := unifyConcrete(t, "#LoadNode", doc); (err == nil) != accepted {
			t.Errorf("#LoadNode of %s: %v, want accepted = %v", doc, err, accepted)
		}
		if err := unifyConcrete(t, "#StoreValue", `{node: {"box.deploy": `+doc+`}}`); (err == nil) != accepted {
			t.Errorf("#StoreValue of %s: %v, want accepted = %v", doc, err, accepted)
		}
	}
	if err := unifyConcrete(t, "#KindNode", `{`+node+`, file: {}}`); err == nil {
		t.Error("#KindNode accepted file, which no rule sees (D-ROLE-8)")
	}
}

// D-PROTO-21: a load without a node of the asked kinds answers the empty set, which is an answer and not no store.
func TestAnEmptyNodeSetIsAPresentArm(t *testing.T) {
	text, err := json.Marshal(spec.StoreValueWire{Node: &spec.NodeSet{}})
	if err != nil || string(text) != `{"node":{}}` {
		t.Fatalf("an empty node set is %s (%v), want {\"node\":{}}", text, err)
	}
	if err := unifyConcrete(t, "#StoreValue", string(text)); err != nil {
		t.Errorf("#StoreValue refused %s: %v", text, err)
	}
}

// D-SCH-7: the `to` of a pull has a type of its own, so every #RelPath of a node is a file of its repository.
func TestAPullNamesAPlaceInItsVolume(t *testing.T) {
	for _, arm := range []string{`url: "https://example.org/m.bin"`, `source: "model-files"`} {
		for to, accepted := range map[string]bool{"checkpoints/m.bin": true, "../m.bin": false, "/m.bin": false, "$HOME/m.bin": false} {
			doc := fmt.Sprintf(`{%s, to: %q}`, arm, to)
			if err := unifyConcrete(t, "#Pull", doc); (err == nil) != accepted {
				t.Errorf("#Pull of %s: %v, want accepted = %v", doc, err, accepted)
			}
		}
	}
	for _, arm := range []string{"url", "source"} {
		field := compileShipped(t).LookupPath(cue.MakePath(cue.Def("PullAlt"), cue.Str(arm), cue.Str("to").Optional()))
		if _, path := field.ReferencePath(); path.String() != "#VolumePath" {
			t.Errorf("to of a pull with %s is a %q, want #VolumePath", arm, path)
		}
	}
}
