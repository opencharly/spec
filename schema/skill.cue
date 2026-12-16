package schema

// CUE schema for the `skill` KIND — the `skill:` node, a first-party kind word (DESIGN §15).
//
// A skill's body is derived from the node's name and lives in a FILE — `.agents/skills/<name>/SKILL.md`
// plus `references/<stem>.md`; an `agent` entry is a sub-agent definition whose body is
// `.agents/agents/<name>.md` — never authored in the node (DESIGN §15, P3). The body is content of
// the stack that composes the candy its `owner:` names: it compiles to `file:` copy actions at the
// derived path, and the skill is carried in the stack's `skill` label (DESIGN §16.6, D-VAL-27).
//
// DESIGN.cue #Skill, @owner(doc): the shape here implements it.
#Skill: {
	description!: #Text
	family!:      #Name
	category:     *"development" | or(_skillCategoryWord)
	trigger?:     #TextSet
	agent?:       #SkillAgent
	owner?:       #Name // the candy whose composed chain carries the skill's body and its `skill` label (DESIGN §16.6)
}
#SkillAgent: {model: *"inherit" | #Text, tool?: #TextSet}

// --- vocabulary tables (S3) --------------------------------------------------
// Every closed set of words is a table keyed by word, `<x>Word` is derived from it,
// and the enum an author meets is `or(<x>Word)` — so the table and the enum cannot
// disagree and a new word is ONE row here. `@vocab` names the owner (§3.1): these
// sets are compiled into THIS contract module, so the owner is `spec`.
//
// Each table is named after its word when that name is unique in the schema, and
// `<definition><Field>` when it is not; the comment above it names its site.

// #Skill.category
_skillCategory: {development: {}, commands: {}, kind: {}, images: {}} @vocab(spec)
_skillCategoryWord: [for w, _ in _skillCategory {w}]
