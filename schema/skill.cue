package schema

// CUE schema for the `skill` KIND — the `skill:` node, a first-party kind word (DESIGN §15).
//
// A skill's file is at the `location` the node authors — a `SKILL.md` with its `references/<stem>.md`
// files beside it, or an agent definition's file when `agent:` is set — and its text is never
// authored in the node (DESIGN §15, D-KIND-6). Its moniker is its file's frontmatter `name`. The file
// is content of the stack that composes the candy its `owner:` names: it compiles to `file:` copy
// actions, a skill's into each harness service's `skill_dir` as `<skill_dir>/<moniker>/SKILL.md` and an
// agent definition's into its `agent_dir` as `<agent_dir>/<moniker>.md`, and the skill is carried in the
// stack's `skill` label (DESIGN §15, §16.6, D-VAL-27).
//
// DESIGN.cue #Skill, @owner(doc): the shape here implements it.
#Skill: {
	description!: #Text
	location!:    #RelPath // D-KIND-6: the repository-relative path of its file: a `SKILL.md`, or an agent definition's file when `agent:` is set (DESIGN §15)
	family!:      #Name
	category:     *"development" | or(_skillCategoryWord)
	trigger?:     #TextSet
	agent?:       #SkillAgent
	owner?:       #Name // the candy whose composed chain carries the skill's file and its `skill` label (DESIGN §16.6)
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
