package schema_test

// skill_source_test.go — the `skill:` kind's schema (DESIGN §15): the node carries its routing and
// agent metadata, and its body is derived from the node's name in a FILE (`.agents/skills/<name>/
// SKILL.md`, `.agents/agents/<name>.md`), never authored in the node. The owning candy declares the
// tree its skills are read from with `skills:`.

import (
	"testing"

	"cuelang.org/go/cue"
	"github.com/opencharly/spec/spec"
)

// The generated Go must carry #Candy.skills. A COMPILE-TIME assertion, deliberately: the field is
// generated from the CUE and never hand-transcribed, so its absence from the generated types is a
// build failure — the strongest form this wiring check can take, and one the repo's
// TestGenReproducible cannot give (reproducibility says the file matches its generator, not that a
// given field exists).
var _ = spec.Candy{Skills: []string{".agents/skills"}}

// TestSkill_AcceptsRoutingMetadataOnly — the node's shape: description, family, owner, trigger and
// category; the markdown body lives at .agents/skills/<name>/SKILL.md.
func TestSkill_AcceptsRoutingMetadataOnly(t *testing.T) {
	const routingOnly = `{
	description: "branch-per-change, PR-only landing."
	family:      "internals"
	owner:       "charly-internals"
	trigger:     ["editing a skill entity", "the marketplace corpus"]
}`
	if err := unifyDefMode(t, "#Skill", routingOnly, cue.Concrete(true)); err != nil {
		t.Errorf("#Skill rejects a routing-only node:\n%v", err)
	}
}

// TestSkill_AcceptsAnAgentDefinition — `agent:` carries the sub-agent frontmatter (DESIGN #SkillAgent).
func TestSkill_AcceptsAnAgentDefinition(t *testing.T) {
	const agent = `{
	description: "The review harness, a coding agent's command line."
	family:      "internals"
	owner:       "charly-internals"
	agent: {model: "inherit", tool: ["git", "gh"]}
}`
	if err := unifyDefMode(t, "#Skill", agent, cue.Concrete(true)); err != nil {
		t.Errorf("#Skill rejects an agent definition:\n%v", err)
	}
}

// TestSkill_RefusesTheRetiredInlineBody — the body is a file, never authored in the node: the
// retired in-line fields (content, references, name, triggers, type, model, tools) are refused.
func TestSkill_RefusesTheRetiredInlineBody(t *testing.T) {
	const inline = `{
	description: "branch-per-change, PR-only landing."
	family:      "internals"
	owner:       "charly-internals"
	content:     "# git-workflow\n\n…"
}`
	if err := unifyDefMode(t, "#Skill", inline, cue.Concrete(true)); err == nil {
		t.Error("#Skill accepted an in-line content body — the body is derived from the node's name in a file")
	}
}

// TestSkill_DescriptionStaysNonEmpty — "optional" must not mean "unconstrained": an authored empty
// description is still a typo (the frontmatter description is the public subtitle on
// opencharly.ai), so the !="" refinement survives.
func TestSkill_DescriptionStaysNonEmpty(t *testing.T) {
	const empty = `{
	family:      "internals"
	owner:       "charly-internals"
	description: ""
}`
	if err := unifyDefMode(t, "#Skill", empty, cue.Concrete(true)); err == nil {
		t.Error(`#Skill accepted an empty description — the !="" refinement is gone`)
	}
}

// TestCandy_AcceptsSkillsTrees — the candy declares where its skills are read from. `.agents/skills`
// is the declared default, so this is the explicit form; a repo that keeps its skills elsewhere is
// the reason the key exists. #Candy is CLOSED, so this case is a `field not allowed` before the
// change.
func TestCandy_AcceptsSkillsTrees(t *testing.T) {
	const declared = `{
	description: "concept candy owning this family's skills"
	skills:      [".agents/skills"]
}`
	if err := unifyDefFinal(t, "#Candy", declared); err != nil {
		t.Errorf("#Candy rejects a declared skills tree:\n%v", err)
	}
}

// TestCandy_RejectsAnEmptySkillsEntry — a path element is a real path: the empty string would make
// the generator read the repo root and publish whatever it found there.
func TestCandy_RejectsAnEmptySkillsEntry(t *testing.T) {
	const emptyEntry = `{
	description: "concept candy owning this family's skills"
	skills:      [""]
}`
	if err := unifyDefFinal(t, "#Candy", emptyEntry); err == nil {
		t.Error(`#Candy accepted an empty skills entry — the !="" constraint is gone`)
	}
}
