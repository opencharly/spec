package schema

// CUE schema for the `hook` KIND — the `hook:` node, a first-party kind word (DESIGN §15).
//
// A hook's script is at the `location` the node authors, and is emitted as it stands, with its `mode`:
// the node never names the script's language, which is the file's own (DESIGN §15, D-KIND-6).
// `wire: false` emits the script without wiring it into the harness's settings: an auxiliary script.
//
// DESIGN.cue #Hook, @owner(doc): the shape here implements it.
#Hook: {
	description!: #Text
	location!:    #RelPath // D-KIND-6: the repository-relative path of the hook's script (DESIGN §15)
	event!:       or(_hookEventWord)
	matcher?:     #Text
	when?:        #Matcher // the extra settings.json condition the emitted hook carries
	mode?:        #FileMode // the mode of the file the hook is emitted as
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
