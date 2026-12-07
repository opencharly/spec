package schema_test

// doc_test.go — the #Doc closedness corpus: the doc: kind's value contract
// (schema/doc.cue) accepts the minimal and the full authored node and refuses
// anything outside the closed struct — the mirror of the marketplace:, skill:
// and hook: kind-value gates. The kind word's recognition is not special-cased
// (spec/doc_test.go).

import (
	"testing"

	"cuelang.org/go/cue"
)

// minimalDoc is the smallest valid node: the required description, every other
// field at its default.
const minimalDoc = `{description: "The generated half of the documentation site."}`

// fullDoc is the complete authored node.
const fullDoc = `{
	description:   "The generated half of the documentation site."
	release_repo:  ["opencharly/plugin-review", "opencharly/plugin-pipeline"]
	extra_repo:    ["opencharly/plugin-gh"]
	projection:    ["registry", "recipe"]
	hand_authored: ["dock", "forge"]
	landing:       "README.md"
}`

func TestDoc_ValidatesMinimalNode(t *testing.T) {
	if err := unifyDef(t, "#Doc", minimalDoc); err != nil {
		t.Errorf("#Doc rejects the minimal node:\n%v", err)
	}
}

func TestDoc_ValidatesFullNode(t *testing.T) {
	if err := unifyDef(t, "#Doc", fullDoc); err != nil {
		t.Errorf("#Doc rejects the full node:\n%v", err)
	}
}

// TestDoc_RejectsUnknownFields — a typo'd or retired key is refused, never ignored:
// the generator never runs on a node that says what it does not know. The keys of the
// retired #DocsConfig shape are among them, so an un-migrated node fails at load.
func TestDoc_RejectsUnknownFields(t *testing.T) {
	for _, tc := range []struct{ name, patch string }{
		{"top level", `{description: "d", bogus: true}`},
		{"the retired sources block", `{description: "d", sources: {release_repos: ["plugin-review"]}}`},
		{"the retired projections block", `{description: "d", projections: {cli: true}}`},
		{"the retired gates block", `{description: "d", gates: {prune: true}}`},
		{"the retired marketplace block", `{description: "d", marketplace: {path: "marketplace"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := unifyDef(t, "#Doc", tc.patch); err == nil {
				t.Error("#Doc accepted an unknown field — the closed struct constrains nothing")
			}
		})
	}
}

// TestDoc_RejectsInvalidValues — each field's constraint holds.
func TestDoc_RejectsInvalidValues(t *testing.T) {
	for _, tc := range []struct{ name, patch string }{
		{"a projection word outside the table", `{description: "d", projection: ["providers"]}`},
		{"a duplicate projection word", `{description: "d", projection: ["cli", "cli"]}`},
		{"a bare repository name", `{description: "d", release_repo: ["plugin-review"]}`},
		{"a github.com-prefixed repository", `{description: "d", release_repo: ["github.com/opencharly/plugin-review"]}`},
		{"a duplicate repository", `{description: "d", extra_repo: ["opencharly/plugin-gh", "opencharly/plugin-gh"]}`},
		{"landing as a bool", `{description: "d", landing: true}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := unifyDef(t, "#Doc", tc.patch); err == nil {
				t.Error("#Doc accepted an invalid value — the field constrains nothing")
			}
		})
	}
}

// TestDoc_RequiresDescription — description is required (D-KIND-3: every node has
// one). A missing top-level field is reported only under concrete validation.
func TestDoc_RequiresDescription(t *testing.T) {
	if err := unifyDefMode(t, "#Doc", `{projection: ["cli"]}`, cue.Concrete(true)); err == nil {
		t.Error("#Doc accepted a node without a description")
	}
}
