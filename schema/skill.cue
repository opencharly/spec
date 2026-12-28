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
// DESIGN.cue #SkillFields and #Skill: the shapes here implement them.

// #SkillFields — the fields of a `skill` node, which its label carries too (#LabelSkill).
#SkillFields: {
	description!: #Text
	location!:    #RelPath // D-KIND-6: the repository-relative path of its file: a `SKILL.md`, or an agent definition's file when `agent:` is set (DESIGN §15)
	family!:      #Name
	category:     *"development" | #SkillCategoryWord
	trigger?:     #TextSet
	agent?:       #SkillAgent @go(,optional=nillable) // set and empty is an agent definition too
	owner?:       #Ref @ref(candy, box) // the candy whose composed chain carries the skill's file and its `skill` label (DESIGN §16.6)
}
#Skill: {#SkillFields...}
#SkillAgent: {model: *"inherit" | #Text, tool?: #TextSet}

// --- vocabulary tables (S3) --------------------------------------------------
// Every closed set of words is a table keyed by word, `<x>Word` is derived from it,
// and the enum an author meets is `or(<x>Word)` — so the table and the enum cannot
// disagree and a new word is ONE row here. `@vocab` names the owner (§3.1): these
// sets are compiled into THIS contract module, so the owner is `spec`.
//
// Each table is named after its word when that name is unique in the schema, and
// `<definition><Field>` when it is not; the comment above it names its site.

// #SkillCategoryWord — the category of a skill and of a marketplace's family.
_skillCategory: {development: {}, commands: {}, kind: {}, images: {}} @vocab(spec)
_skillCategoryWord: [for w, _ in _skillCategory {w}]
#SkillCategoryWord: or(_skillCategoryWord)
