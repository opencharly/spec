package schema

// section.cue — the first-party plugins' own sections of the LOCAL document (DESIGN D-STORE-2,
// D-STORE-15, D-STORE-16). A section is the machine's, never a project's (D-DOC-2): a repository's
// document carries none of it. Spec carries these shapes because several modules read them — the
// build drive (sdk/buildkit), the box and check commands and the retention engine — so their one
// home is the contract module, as #Buildkit already was.

// #DocumentSection is the first-party half of the `section:` directive: each plugin's own section
// under its own schema. #NodeDoc admits any other plugin's section beside these, which that
// plugin's own module types.
#DocumentSection: {
	build?:      #BuildSection      @go(Build,optional=nillable)
	operations?: #OperationsSection @go(Operations,optional=nillable)
}

// D-STORE-15: the build plugin's section — how this machine builds. Every field is optional, and the
// build plugin's own default applies where it is absent.
#BuildSection: {
	concurrency?:              #Count @go(Concurrency,type=*int)            // how many boxes build at once
	action_concurrency?:       #Count | "auto" @go(ActionConcurrency,type=*ActionConcurrency) // how many IR actions of one build run at once; `auto` is the host's CPU count, at most action_concurrency_limit
	action_concurrency_limit?: #Count @go(ActionConcurrencyLimit,type=*int)  // the ceiling `auto` takes
	context_ignore?:           #TextSet @go(ContextIgnore)                    // paths kept out of every build context, beside the build plugin's own
	cache?:                    or(_buildCacheWord) @go(Cache)                 // where the build cache is kept between builds
	daemon?:                   #Buildkit @go(Daemon,optional=nillable)       // the build daemon's own settings
}
// `ci` is the CI runner's own cache, which the build plugin maps to its daemon's backend (D-NAME-3).
_buildCache: {image: {}, registry: {}, ci: {}, none: {}} @vocab(spec)
_buildCacheWord: [for w, _ in _buildCache {w}]

// D-STORE-16: the operations plugin's section — what `charly clean` keeps.
#OperationsSection: {
	retention?: #Retention @go(Retention,optional=nillable)
}
#Retention: {
	image?:     #Count @go(Image,type=*int)    // the newest tags of each box kept
	check_run?: #Count @go(CheckRun,type=*int) // the newest check-run records of each check instance kept
}
