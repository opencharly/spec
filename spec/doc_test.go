package spec

// doc_test.go — the `doc` kind's routing and round trip for the #Doc contract
// (schema/doc.cue). It routes exactly like the marketplace:, skill: and hook:
// kinds:
//
//   - a document carrying a `doc:` node is a node-form document (ClassifyDoc →
//     DocShapeNode);
//   - the #NodeDoc gate accepts it structurally: `doc` is a non-directive
//     top-level key on the generic #Node spine, so the walk surfaces
//     `<name>: {doc: <body>}` as one entity, decoded into spec.Doc;
//   - `doc` has no entry in spec.DocDirectives (asserted below: an entry would
//     make the loader consume it as a directive instead of a node);
//   - the kind word is recognized by its registered ClassKind provider, like
//     every plugin-provided kind; this module owns only the contract.
//
// The #NodeDoc gate below compiles the same concatenation the runtime gate runs.

import (
	"reflect"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"gopkg.in/yaml.v3"

	"github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemaconcat"
)

// authoredDocNode is the authoring shape: one charly.yml entity named "site"
// whose single kind discriminator is `doc`, carrying every #Doc field.
const authoredDocNode = `site:
    doc:
        description: The generated half of the documentation site.
        release_repo: [opencharly/plugin-review, opencharly/plugin-pipeline]
        extra_repo: [opencharly/plugin-gh]
        projection: [registry, recipe]
        hand_authored: [dock, forge]
        landing: README.md
`

func TestDocNode_IsANodeFormDocument(t *testing.T) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(authoredDocNode), &doc); err != nil {
		t.Fatalf("parse authored doc node: %v", err)
	}
	shape, err := ClassifyDoc(&doc)
	if err != nil {
		t.Fatalf("ClassifyDoc rejected the doc-carrying document: %v", err)
	}
	if shape != DocShapeNode {
		t.Fatalf("ClassifyDoc = %v, want DocShapeNode", shape)
	}
}

func TestDocNode_PassesTheNodeDocGate(t *testing.T) {
	src, _, err := schemaconcat.ConcatSchema(schema.FS, ".", nil)
	if err != nil {
		t.Fatalf("concat schema: %v", err)
	}
	compiled := cuecontext.New().CompileString(src)
	if compiled.Err() != nil {
		t.Fatalf("the shipped schema does not compile: %v", compiled.Err())
	}
	gate := compiled.LookupPath(cue.ParsePath("#NodeDoc"))
	if !gate.Exists() {
		t.Fatal("#NodeDoc is not defined in the shipped schema")
	}
	doc := compiled.Context().CompileString(`{
		site: {
			doc: {
				description: "The generated half of the documentation site."
				projection: ["registry"]
			}
		}
	}`)
	unified := gate.Unify(doc)
	if unified.Err() != nil {
		t.Fatalf("#NodeDoc gate rejected the doc node:\n%v", unified.Err())
	}
	if err := unified.Validate(cue.Concrete(false)); err != nil {
		t.Fatalf("#NodeDoc gate validation failed for the doc node:\n%v", err)
	}
}

func TestDocIsNotADocDirective(t *testing.T) {
	for _, d := range DocDirectives {
		if d == "doc" {
			t.Fatal("doc is in DocDirectives — it must stay a kind node on the generic #Node spine, like skill, hook and marketplace")
		}
	}
}

// TestDoc_GeneratedTypeRoundTrips — the generated type is the decode target: the
// authored body decodes into spec.Doc and survives marshal → decode unchanged.
func TestDoc_GeneratedTypeRoundTrips(t *testing.T) {
	body := docBody(t, authoredDocNode)
	var d Doc
	if err := body.Decode(&d); err != nil {
		t.Fatalf("decode doc body into spec.Doc: %v", err)
	}
	if d.Description != "The generated half of the documentation site." {
		t.Errorf("description = %q", d.Description)
	}
	if !reflect.DeepEqual(d.ReleaseRepo, []string{"opencharly/plugin-review", "opencharly/plugin-pipeline"}) {
		t.Errorf("release_repo = %v", d.ReleaseRepo)
	}
	if !reflect.DeepEqual(d.ExtraRepo, []string{"opencharly/plugin-gh"}) {
		t.Errorf("extra_repo = %v", d.ExtraRepo)
	}
	if !reflect.DeepEqual(d.Projection, []string{"registry", "recipe"}) {
		t.Errorf("projection = %v", d.Projection)
	}
	if !reflect.DeepEqual(d.HandAuthored, []string{"dock", "forge"}) {
		t.Errorf("hand_authored = %v", d.HandAuthored)
	}
	if d.Landing != "README.md" {
		t.Errorf("landing = %q", d.Landing)
	}
	re, err := yaml.Marshal(&d)
	if err != nil {
		t.Fatalf("marshal spec.Doc: %v", err)
	}
	var again Doc
	if err := yaml.Unmarshal(re, &again); err != nil {
		t.Fatalf("re-decode marshaled spec.Doc: %v", err)
	}
	if !reflect.DeepEqual(d, again) {
		t.Errorf("round-trip mismatch:\ngot  %+v\nwant %+v", again, d)
	}
}

// docBody returns the `doc` kind value of the "site" entity of an authored
// document, the node the walk hands the documentation plugin.
func docBody(t *testing.T, docText string) *yaml.Node {
	t.Helper()
	var doc map[string]yaml.Node
	if err := yaml.Unmarshal([]byte(docText), &doc); err != nil {
		t.Fatalf("parse: %v", err)
	}
	node, ok := doc["site"]
	if !ok || node.Kind != yaml.MappingNode {
		t.Fatal("no site entity in the authored document")
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == "doc" {
			return node.Content[i+1]
		}
	}
	t.Fatal("the site entity carries no doc discriminator")
	return nil
}
