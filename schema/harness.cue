package schema

// The `harness` node: an AI CLI invocation a `harness_run` or `harness_check` step names (DESIGN §15).
// The harness runs on the host.

// The words of a harness's `permission`: what it may do to the surface it drives. `standard`, the
// default, observes only.
_permission: {standard: {}, bounded: {}, unrestricted: {}} @vocab(spec)
_permissionWord: [for w, _ in _permission {w}]
#PermissionWord: or(_permissionWord)

#Harness: {
	description!: #Text
	argv!: [...#Text]
	model?: #Text
	need?:  #Need
	use?:   #Use
	// The tools this harness may call by default; a step's own `tool` narrows it, as `llm` does.
	tool?: [...#Text]
	// `standard` observes only, so it is the default.
	permission: *"standard" | or(_permissionWord)
	// How the prompt reaches the CLI: on its argv, or through a file it reads.
	prompt_via: *"argv" | "file" @go(PromptVia)
	// How the CLI reports its own version.
	version_command?: [...#Text] @go(VersionCommand)
	timeout?: #Duration
	env?: {[#EnvName]: #Text}
	// D-STORE-13: the harness runs on the host.
	working_dir?: #HostPath @go(WorkingDir)
	// The shape the tool's own output is parsed as (e.g. a line-delimited stream).
	output_format?: #Text @go(OutputFormat)
	// How often progress is sampled, and how long with none ends the run.
	progress?: #HarnessProgress
}

#HarnessProgress: {
	interval?:       #Duration
	no_improvement?: #Duration @go(NoImprovement)
}
