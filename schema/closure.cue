package schema

// closure.cue — the host `closure` method's shapes (§4.6, D-PLUG-6), PORTED from DESIGN.cue.
//
// DESIGN.cue declares the plugin closure report at :1642-1644. This file is that declaration
// moved into the contract module so the Go types can be generated from it: the method table's
// `closure` row (protocol/schema/schema.cue) carries these shapes as JSON, and core, which answers
// the row, and the sdk executor, which asks it, share ONE typed value. The NAMES, the FIELD SETS
// and the `run` words are DESIGN.cue's.

// _pluginRun — how a plugin runs: inside charly's own process, or as its own binary (DESIGN.cue:1227).
_pluginRun: {in_process: {}, binary: {}} @go(-) @vocab(spec)
_pluginRunWord: [for w, _ in _pluginRun {w}]

// #ClosureInput — the request carries no selector: core derives the project from the dispatch it
// serves (D-PROTO-12).
#ClosureInput: {}

// #ClosureOutput — the plugin closure as a flat list; `via` names every declaring path (D-PLUG-8).
#ClosureOutput: {plugin!: [...#ClosurePlugin]}

// #ClosurePlugin — one plugin of the closure: its word, repository and release (absent under a
// D-REF-9 override, which names the working-tree path in `override`), the declaring paths that
// brought it in, the registry keys it provides, whether the project uses it, and how it runs.
#ClosurePlugin: {
	word!:     #Name
	repo!:     #Repo
	release?:  #Release
	override?: #Text
	via!:      [...[...#Name]]
	provide!:  [...#Key]
	used!:     bool
	run!:      or(_pluginRunWord)
}
