package schema

import "list"

// closure.cue — the shapes the host `closure` method carries (§4.6, D-PLUG-6).
//
// The method table's `closure` row (protocol/schema/schema.cue) carries these shapes as JSON, so
// core, which answers the row, and the sdk executor, which asks it, share ONE typed value. The
// field set and the `run` words are the ones DESIGN.cue declares.

// _pluginRun — how a plugin runs: inside charly's own process, or as its own binary.
_pluginRun: {in_process: {}, binary: {}} @vocab(spec)
_pluginRunWord: [for w, _ in _pluginRun {w}]

// #ClosureInput — the request carries no selector: core derives the project from the dispatch it
// serves (D-PROTO-12).
#ClosureInput: {}

// #ClosureOutput — the plugin closure as a flat list; `via` names every declaring path (D-PLUG-8).
#ClosureOutput: {plugin!: [...#ClosurePlugin]}

// #ClosurePlugin — one plugin of the closure: its word, repository, rev and the tags that reached
// it (absent under a D-REF-9 override, which names the working-tree path in `override`), the declaring paths that
// brought it in, the registry keys it provides, whether the project uses it, and how it runs.
#ClosurePlugin: {
	word!:     #Name
	repo!:     #Repo
	rev?:      #Rev
	tag?:      [...#RepositoryTag] & list.UniqueItems()
	override?: #Text
	via!:      [...[...#Name]]
	provide!:  [...#Key]
	used!:     bool
	run!:      or(_pluginRunWord)
}
