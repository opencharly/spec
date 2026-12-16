package schema

// CUE schema for the `hook` KIND — the `hook:` node, a first-party kind word (DESIGN §15).
//
// A hook's body is derived from the node's name and lives in a FILE —
// `.agents/hooks/<name>.<language>` — never authored in the node (DESIGN §15, P3). `wire: false`
// emits the script without wiring it into the harness's settings: an auxiliary script.
//
// DESIGN.cue #Hook, @owner(doc): the shape here implements it.
#Hook: {
	description!: #Text
	event!:       or(_hookEventWord)
	matcher?:     #Text
	when?:        #Matcher // the extra settings.json condition the emitted hook carries
	mode?:        #FileMode // the mode of the file the hook is emitted as
	language:     *"sh" | or(_hookLanguageWord)
	wire:         *true | bool // false emits the script WITHOUT wiring it into the harness's settings: an auxiliary script
}

// --- vocabulary tables (S3) --------------------------------------------------
// Every closed set of words is a table keyed by word, `<x>Word` is derived from it,
// and the enum an author meets is `or(<x>Word)` — so the table and the enum cannot
// disagree and a new word is ONE row here. `@vocab` names the owner (§3.1): these
// sets are compiled into THIS contract module, so the owner is `spec`.
//
// Each table is named after its word when that name is unique in the schema, and
// `<definition><Field>` when it is not; the comment above it names its site.

// #Hook.language
_hookLanguage: {sh: {}, py: {}} @vocab(spec)
_hookLanguageWord: [for w, _ in _hookLanguage {w}]
// #Hook.event — the harness's own event name is the row's native (D-NAME-3)
_hookEvent: [#Word]: #NativeRow
_hookEvent: {
	session_start:      {native: "SessionStart"}
	user_prompt_submit: {native: "UserPromptSubmit"}
	pre_tool_use:       {native: "PreToolUse"}
	post_tool_use:      {native: "PostToolUse"}
	stop:               {native: "Stop"}
} @vocab(spec)
_hookEventWord: [for w, _ in _hookEvent {w}]
