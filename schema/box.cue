package schema

// CUE schema for IMAGES. #Box validates ONE image entity — a `candy:` node carrying
// `base:`/`from:` (the former `box:` kind, merged INTO `candy:` by EDGE-INHERIT cutover
// D; the image arm of #CandyValue) in a discovered box/<distro>/box/<name>/charly.yml.
// Per-entity model.
// CLOSED (an unknown key is a typo). Shared defs (#Step/#Security/#Shell/
// #EntityRef) come from 00_common.cue. Source of truth: charly/config.go
// BoxConfig (the `defaults:` block reuses BoxConfig but is NOT validated against
// #Box — only box ENTITIES are — so every BoxConfig field is modeled here even
// when only `defaults:` authors it).

// Package formats (BoxConfig.Build / BuildFormats). Named #BuildFormat to avoid
// colliding with distro.cue's #Format (the package-format definition struct).
#BuildFormat: or(_buildFormatWord) @go(-)

// Builder build-type slots (BoxConfig.Produce + BoxConfig.Builder keys).
#BuildType: or(_buildTypeWord) @go(-)

// MergeConfig (config.go). CLOSED.
#BoxMerge: {
	auto?:         bool
	max_mb?:       int & >=0 @go(MaxMB,type=int)
	max_total_mb?: int & >=0 @go(MaxTotalMB,type=int)
}

// AliasConfig (config.go). CLOSED. command defaults to name when omitted.
#BoxAlias: {
	name:     string & !=""
	command?: string & !=""
}

// ReadinessConfig (config.go / readiness_config.go) — the `defaults.readiness:`
// bounds for the unified pollUntil readiness primitive (poll.go). CLOSED. Every
// field is a Go time.ParseDuration string; absent → the named fallback const in
// poll.go. Defaults-only (reuses the BoxConfig type), but modeled here per the
// #Box completeness invariant in this file's header. The Resolve()-time ordering
// invariants (interval <= no_progress <= absolute_cap; poll_interval_local <=
// stop_grace <= absolute_cap) are cross-field and stay in Go (validateOrdering).
#Readiness: {
	poll_interval_local?:  #Duration @go(PollIntervalLocal)
	poll_interval_remote?: #Duration @go(PollIntervalRemote)
	poll_interval_heavy?:  #Duration @go(PollIntervalHeavy)
	per_attempt?:          #Duration @go(PerAttempt)
	per_attempt_heavy?:    #Duration @go(PerAttemptHeavy)
	no_progress?:          #Duration @go(NoProgress)
	absolute_cap?:         #Duration @go(AbsoluteCap)
	stop_grace?:           #Duration @go(StopGrace)
}

// base and from are mutually exclusive; neither is also valid (scratch box).
// The entity-level base⊻from mutual-exclusion is enforced in GO
// (BoxConfig.HasBaseFromConflict, surfaced by validateBoxBaseFrom in validate.go
// and resolveBase in config.go) — NOT by a trailing `& ({from?: _|_} |
// {base?: _|_})` disjunction. `cue exp gengotypes` collapses an entity-level
// top-level disjunction to an EMPTY `struct{}`, which would make spec.Box useless
// as a drop-in for BoxConfig; the plain closed struct below generates the full
// field set, and the Go rule restores the XOR. The struct stays CLOSED (no `...`)
// so an unknown key is still a typo.
#Box: {
	name?:        #EntityRef
	description?: string & !=""
	enabled?:     bool @go(,type=*bool)

	base?:                    string & !=""
	from?:                    string & =~"^builder:[a-z0-9]+(-[a-z0-9]+)*$"
	bootstrap_builder_image?: string & !="" @go(BootstrapBuilderImage)

	platform?: [...(string & =~"^[a-z][a-z0-9]*/[a-z0-9]+")] @go(Platforms)
	tag?:      string & !=""
	registry?: string & !=""

	distro?: [...(string & !="")]
	// BuildFormats: a scalar OR a list on the wire (#BuildFormats UnmarshalYAML
	// normalizes "rpm" → ["rpm"]); the Go field is []string. gengotypes degrades
	// the disjunction to `any`, so pin the Go shape explicitly (the typed enum is
	// a future enhancement — collapse for now).
	build?: (#BuildFormat | [...#BuildFormat]) @go(Build,type=[]string)

	candy?: [...#CandyRef]

	// A box declares NO port: — its endpoints are inherited from the candy chain
	// (`provide: endpoint`), and a deployment publishes them by name (D-PUB-1). A
	// residual box `port:` is rejected by CUE closedness (an unknown field).

	user?:        string & !=""
	uid?:         int & >=0 @go(UID,type=*int)
	gid?:         int & >=0 @go(GID,type=*int)
	user_policy?: *"auto" | or(_userPolicyWord) @go(UserPolicy)

	builder?: {[string]: string & !=""}
	produce?: [...#BuildType]

	env?: {PATH?: _|_, [string]: #StrVal} @go(Env,type=map[string]string)
	env_file?:   string & !="" @go(EnvFile)
	security?:   #Security @go(Security,optional=nillable)
	network?:    string & !=""
	// init — pin the box's init system instead of letting composition auto-detect it.
	// Every value here must be an init the build vocabulary actually defines
	// (charly.yml's `init:` entities): a word the vocabulary knows but this enum
	// omits is unselectable, which is what kept `openrc` out of reach despite being
	// a first-class init with its own service_template, management commands and
	// unit_path_template.
	init?:       or(_boxInitWord)
	data_image?: bool @go(DataImage)
	bootc?:      bool // image is bootc-bootable (for `charly vm build` → qcow2)
	readiness?:  #Readiness @go(Readiness,optional=nillable)

	// OCI entrypoint/cmd baked into the image's OCI config (emitted as the final
	// Containerfile ENTRYPOINT/CMD directives). OPT-IN and empty by default: a normal
	// charly image bakes no command and the deploy-time init (supervisord/systemd)
	// is injected instead. Declare these ONLY when something spawns the image
	// directly from its baked OCI config with no charly deploy in the loop — e.g. an
	// embedded controller (like AgentTeams) spawning child manager/worker containers
	// through a runtime socket. `cmd: []` clears the base image's inherited default
	// command; a declared entrypoint with no `cmd:` is auto-cleared at emission, so
	// the entrypoint runs bare.
	entrypoint?: [...(string & !="")] @go(Entrypoint, type=[]string)
	cmd?:        [...(string & !="")] @go(Cmd, type=[]string)

	jobs?:                  int & >=1 @go(,type=*int)
	stage_parallelism?:     int & >=0 @go(StageParallelism,type=*int)     // 0 = auto (min(NCPU, cap)) — stages of ONE build
	stage_parallelism_cap?: int & >=1 @go(StageParallelismCap,type=*int)  // ceiling for the auto calc
	context_ignore?:        [...(string & !="")] @go(ContextIgnore)
	cache?:                 or(_cacheWord)
	keep_images?:           int & >=0 @go(KeepImages,type=*int)
	keep_check_runs?: int & >=0 @go(KeepCheckRuns,type=*int)

	merge?: #BoxMerge @go(Merge,optional=nillable)
	alias?: [...#BoxAlias]

	// buildkit — the buildkitd DAEMON settings this PROJECT authors (read from
	// `defaults.buildkit`; one daemon serves every box, so a box-level value is ignored).
	// Rendered into buildkitd.toml by the build drive.
	buildkit?: #Buildkit @go(Buildkit,optional=nillable)

	plan?: [...#Step]
	check_level?: *"noagent" | or(_checkLevelWord) @go(CheckLevel)

	shell?: #Shell @go(Shell,optional=nillable)
}

// --- vocabulary tables (S3) --------------------------------------------------
// Every closed set of words is a table keyed by word, `<x>Word` is derived from it,
// and the enum an author meets is `or(<x>Word)` — so the table and the enum cannot
// disagree and a new word is ONE row here. `@vocab` names the owner (§3.1): these
// sets are compiled into THIS contract module, so the owner is `spec`.
//
// Each table is named after its word when that name is unique in the schema, and
// `<definition><Field>` when it is not; the comment above it names its site.

// #BuildFormat
_buildFormat: {rpm: {}, deb: {}, pac: {}, apk: {}} @vocab(spec)
_buildFormatWord: [for w, _ in _buildFormat {w}]
// #BuildType
_buildType: {pixi: {}, npm: {}, cargo: {}, aur: {}, mise: {}} @vocab(spec)
_buildTypeWord: [for w, _ in _buildType {w}]
// #Box.user_policy
_userPolicy: {auto: {}, adopt: {}, create: {}} @vocab(spec)
_userPolicyWord: [for w, _ in _userPolicy {w}]
// #Box.init
_boxInit: {supervisord: {}, systemd: {}, "systemd-container": {}, openrc: {}} @vocab(spec)
_boxInitWord: [for w, _ in _boxInit {w}]
// #Box.cache
_cache: {image: {}, registry: {}, gha: {}, none: {}} @vocab(spec)
_cacheWord: [for w, _ in _cache {w}]
// #Box.check_level
_checkLevel: {noagent: {}, none: {}, build: {}, agent: {}} @vocab(spec)
_checkLevelWord: [for w, _ in _checkLevel {w}]
