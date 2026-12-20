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

// inputDoc unifies a shipped definition (`#NodeInput`, `#ValidateInput`) with a document and returns
// the error, nil when the document satisfies the def.
func inputDoc(t *testing.T, definition, doc string) error {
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
	def := v.LookupPath(cue.ParsePath(definition))
	if !def.Exists() {
		t.Fatalf("%s is not defined in the shipped schema", definition)
	}
	u := def.Unify(ctx.CompileString(doc))
	if err := u.Err(); err != nil {
		return err
	}
	return u.Validate(cue.Concrete(true))
}

const digestA = "sha256:" + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// TestNodeInputIsDesigns pins DESIGN.cue's #NodeInput and #Resolved: the node a method is called with.
func TestNodeInputIsDesigns(t *testing.T) {
	// The positive control: without it the refusals below would pass against a def that refuses
	// everything.
	t.Run("a node with its body and its resolved references is accepted", func(t *testing.T) {
		doc := `{identity: "web", body: {port: 8080}, reference: {db: {kind: "pod", digest: "` + digestA + `", value: {image: "postgres"}}}}`
		if err := inputDoc(t, "#NodeInput", doc); err != nil {
			t.Fatalf("a valid node input is refused: %v", err)
		}
	})
	t.Run("a node that links nothing still names its references, as none", func(t *testing.T) {
		if err := inputDoc(t, "#NodeInput", `{identity: "web", body: {}, reference: {}}`); err != nil {
			t.Fatalf("a node with no references is refused: %v", err)
		}
	})
	refused := map[string]string{
		"no identity":                          `{body: {}, reference: {}}`,
		"no body":                              `{identity: "web", reference: {}}`,
		"no reference map":                     `{identity: "web", body: {}}`,
		"a reference without its digest":       `{identity: "web", body: {}, reference: {db: {kind: "pod", value: {}}}}`,
		"a reference whose kind is not a word": `{identity: "web", body: {}, reference: {db: {kind: "Pod", digest: "` + digestA + `", value: {}}}}`,
		"a digest that is not sha256":          `{identity: "web", body: {}, reference: {db: {kind: "pod", digest: "md5:00", value: {}}}}`,
		"a reference key that is not a ref":    `{identity: "web", body: {}, reference: {"DB": {kind: "pod", digest: "` + digestA + `", value: {}}}}`,
		"a field DESIGN does not write":        `{identity: "web", body: {}, reference: {}, venue: {}}`,
	}
	for name, doc := range refused {
		t.Run("refused: "+name, func(t *testing.T) {
			if err := inputDoc(t, "#NodeInput", doc); err == nil {
				t.Fatalf("%s is accepted", name)
			}
		})
	}

	t.Run("the generated type carries the three wire keys and nothing else", func(t *testing.T) {
		raw, err := json.Marshal(spec.NodeInput{Identity: "web", Body: spec.Opaque{}, Reference: map[string]spec.Resolved{"db": {Kind: "pod", Digest: digestA, Value: spec.Opaque{}}}})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		var got map[string]json.RawMessage
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(got) != 3 || got["identity"] == nil || got["body"] == nil || got["reference"] == nil {
			t.Fatalf("NodeInput on the wire = %s, want exactly identity, body and reference", raw)
		}
		if err := inputDoc(t, "#NodeInput", string(raw)); err != nil {
			t.Fatalf("the generated type's own encoding is refused by #NodeInput: %v", err)
		}
	})
}
