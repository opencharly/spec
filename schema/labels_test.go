package schema_test

// labels_test.go — the OCI label contract's shapes (DESIGN §16.6, D-CANDY-8, D-CANDY-12): #Labels,
// #LabelMount, #LabelSkill and #Alias, as DESIGN.cue defines them.

import (
	"testing"

	"cuelang.org/go/cue"
	"github.com/opencharly/spec/spec"
)

// TestLabels_AcceptTheContract — a #Labels value with the skill and alias rows, each the JSON
// encoding of its concern's authoring definition (#LabelSkill = name + the node's #Skill, #Alias =
// its optional command).
func TestLabels_AcceptTheContract(t *testing.T) {
	const labels = `{
	box: "web-shell"
	os:  "arch.arch"
	mount: [{name: "models", path: "/models", lease: "shared"}]
	alias: {ollama: {}, "ollama-run": {command: "ollama"}}
	skill: [{
		name:        "deploy-skill"
		description: "How to bring a box to life with charly deploy add."
		location:    ".agents/skills/deploy/SKILL.md"
		family:      "core"
		trigger:     ["charly deploy add"]
		owner:       "charly"
	}]
}`
	if err := unifyDefMode(t, "#Labels", labels, cue.Concrete(true)); err != nil {
		t.Errorf("#Labels rejects a contract-shaped label set:\n%v", err)
	}
}

// TestLabelSkill_NeedsTheSkillBody — a skill label entry carries its name and the node's #Skill
// value: a missing description is refused.
func TestLabelSkill_NeedsTheSkillBody(t *testing.T) {
	const noDescription = `{name: "deploy-skill", location: ".agents/skills/deploy/SKILL.md", family: "core"}`
	if err := unifyDefMode(t, "#LabelSkill", noDescription, cue.Concrete(true)); err == nil {
		t.Error("#LabelSkill accepted an entry without its description — the #Skill body is required")
	}
}

// TestLabelSkill_IsGenerated — the generated Go type is a value a label reader can fill.
func TestLabelSkill_IsGenerated(t *testing.T) {
	var s spec.LabelSkillSpec
	s.Name = "deploy-skill"
	s.Family = "core"
	s.Description = "a skill"
	if s.Name == "" || s.Description == "" {
		t.Fatal("spec.LabelSkillSpec is not fillable — the generated type is missing")
	}
}

// TestResolvedCheck_NamesTheNodeThatWroteIt — D-DEP-10: an entry of `step` in a resolved value is a
// check as a label carries it and the node that wrote it; an entry without its node, or whose step is
// an install step, is refused.
func TestResolvedCheck_NamesTheNodeThatWroteIt(t *testing.T) {
	const entry = `{node: "web-server", step: {check: "the page is served", phase: "deployment", command: "true"}}`
	if err := unifyDefMode(t, "#ResolvedCheck", entry, cue.Concrete(true)); err != nil {
		t.Errorf("#ResolvedCheck rejects a resolved check:\n%v", err)
	}
	const noNode = `{step: {check: "the page is served", phase: "deployment", command: "true"}}`
	if err := unifyDefMode(t, "#ResolvedCheck", noNode, cue.Concrete(true)); err == nil {
		t.Error("#ResolvedCheck accepted an entry without the node that wrote it")
	}
	const install = `{node: "web-server", step: {run: "install", command: "true", guard: {creates: "/tmp/x"}}}`
	if err := unifiesWith(compileShipped(t).LookupPath(cue.ParsePath("#ResolvedCheck")), install); err == nil {
		t.Error("#ResolvedCheck accepted an install step")
	}
}
