package schema_test

// skill_source_test.go — the `skill:` kind's schema (DESIGN §15, D-KIND-6): the node carries its
// routing and agent metadata and the `location` of its file; the file's text is never authored in
// the node, and no candy-level tree list stands in for the authored location.

import (
	"testing"

	"cuelang.org/go/cue"
)

// TestSkill_AcceptsRoutingMetadataAndLocation — the node's shape: description, location, family,
// owner, trigger and category.
func TestSkill_AcceptsRoutingMetadataAndLocation(t *testing.T) {
	const node = `{
	description: "branch-per-change, PR-only landing."
	location:    ".agents/skills/git-workflow/SKILL.md"
	family:      "internals"
	owner:       "charly-internals"
	trigger:     ["editing a skill entity", "the marketplace corpus"]
}`
	if err := unifyDefMode(t, "#Skill", node, cue.Concrete(true)); err != nil {
		t.Errorf("#Skill rejects a DESIGN-shaped node:\n%v", err)
	}
}

// TestSkill_AcceptsAnAgentDefinition — `agent:` carries the sub-agent frontmatter (DESIGN #SkillAgent),
// and `location` names the agent definition's file.
func TestSkill_AcceptsAnAgentDefinition(t *testing.T) {
	const agent = `{
	description: "The review harness, a coding agent's command line."
	location:    ".agents/agents/pr-validator.md"
	family:      "internals"
	owner:       "charly-internals"
	agent: {model: "inherit", tool: ["git", "gh"]}
}`
	if err := unifyDefMode(t, "#Skill", agent, cue.Concrete(true)); err != nil {
		t.Errorf("#Skill rejects an agent definition:\n%v", err)
	}
}

// TestSkill_RequiresLocation — the file's path is authored, never derived from the node's key
// (D-KIND-6), so a node without `location` is refused.
func TestSkill_RequiresLocation(t *testing.T) {
	const noLocation = `{
	description: "branch-per-change, PR-only landing."
	family:      "internals"
}`
	if err := unifyDefMode(t, "#Skill", noLocation, cue.Concrete(true)); err == nil {
		t.Error("#Skill accepted a node without location — the path would be derived from the key")
	}
}

// TestSkill_RefusesAnEscapingLocation — `location` is a #RelPath: it never leaves the repository.
func TestSkill_RefusesAnEscapingLocation(t *testing.T) {
	for name, loc := range map[string]string{
		"absolute":   "/etc/skills/x/SKILL.md",
		"parent dir": "../other/SKILL.md",
	} {
		t.Run(name, func(t *testing.T) {
			body := `{description: "d", family: "internals", location: "` + loc + `"}`
			if err := unifyDefMode(t, "#Skill", body, cue.Concrete(true)); err == nil {
				t.Errorf("#Skill accepted location %q, which leaves the repository", loc)
			}
		})
	}
}

// TestSkill_RefusesTheRetiredInlineBody — the file's text is never authored in the node: the
// retired in-line fields are refused.
func TestSkill_RefusesTheRetiredInlineBody(t *testing.T) {
	const inline = `{
	description: "branch-per-change, PR-only landing."
	location:    ".agents/skills/git-workflow/SKILL.md"
	family:      "internals"
	content:     "# git-workflow\n\n…"
}`
	if err := unifyDefMode(t, "#Skill", inline, cue.Concrete(true)); err == nil {
		t.Error("#Skill accepted an in-line content body — the text lives in the file at location")
	}
}

// TestSkill_DescriptionStaysNonEmpty — an authored empty description is a typo (the frontmatter
// description is the public subtitle on opencharly.ai), so the !="" refinement holds.
func TestSkill_DescriptionStaysNonEmpty(t *testing.T) {
	const empty = `{
	location:    ".agents/skills/git-workflow/SKILL.md"
	family:      "internals"
	description: ""
}`
	if err := unifyDefMode(t, "#Skill", empty, cue.Concrete(true)); err == nil {
		t.Error(`#Skill accepted an empty description — the !="" refinement is gone`)
	}
}

// TestCandy_RefusesSkillsTrees — a candy declares no skill tree: each skill authors its own
// `location` (D-KIND-6), and #Candy is closed, so the retired `skills:` list is refused.
func TestCandy_RefusesSkillsTrees(t *testing.T) {
	const declared = `{
	description: "concept candy owning this family's skills"
	skills:      [".agents/skills"]
}`
	if err := unifyDefFinal(t, "#Candy", declared); err == nil {
		t.Error("#Candy accepted a skills tree list — a second, derived source for a skill's file")
	}
}
