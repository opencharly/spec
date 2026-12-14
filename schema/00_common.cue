package schema

import "list"

// Shared CUE definitions referenced by multiple kinds. R3: define each shared
// shape ONCE here, not per-kind. Every schema/*.cue file is one member of the
// `schema` CUE package in this module, and `schemaconcat` strips the clause and
// joins them into the ONE compilation unit the runtime and the generator share
// — so any kind def can reference these directly, from its own file.
//
// The `00_` prefix is a SORT KEY, not a version: CUE excludes a schema file whose
// name starts with `_` from a package load, so the shared-definitions file must
// not carry that prefix; sorting first keeps the concatenation's body order —
// and therefore the generated Go — byte-identical to the pre-package one.

// Execution context for a plan step.
#Context: or(_contextWord) @go(-)

// #OpVerb — the verb DISCRIMINATOR vocabulary: the subset of #Op fields that are
// VERBS (exactly-one-set discriminators), as opposed to the shared modifiers
// (to/mode/content/timeout/…) that decorate them. #Op alone cannot express the
// verb-vs-modifier split (every field is structurally a string/int), so this enum
// is the ONE CUE source naming the verbs — schemagen emits it as spec.OpVerbs
// (the canonical verb set for Op.Kind()'s exactly-one-verb error + the package-main
// VerbCatalog dispatch table, both gated against it). Every name MUST be an #Op
// field (the schemagen gate "OpVerbs ⊆ AuthoringVerbs" proves it) and MUST have a
// VerbCatalog entry (the registry bijection gate proves it). Keep in lockstep with
// the `--- verb discriminators ---` group in #Op.
#OpVerb: or(_opVerbWord) @go(-)

// --- vocabulary tables (S3) -------------------------------------------------------------------
// The three word enums of this file, as ONE row per word each: an extract policy, a cgroup
// namespace and an IPC mode. The Go field types are unchanged (they are plain strings), and a new
// word is one row here rather than a new alternative on a declaration line (§10.1 S3).
_extractPolicy: {
	"tar.gz":  {}
	"tar.xz":  {}
	"tar.zst": {}
	zip:       {}
	none:      {}
	sh:        {}
	"":        {}
} @vocab(spec)
_extractPolicyWord: [for w, _ in _extractPolicy {w}]
_cgroupNS: {
	host:    {}
	private: {}
	"":      {}
} @vocab(spec)
_cgroupNSWord: [for w, _ in _cgroupNS {w}]
_ipcMode: {
	host:      {}
	private:   {}
	shareable: {}
	"":        {}
} @vocab(spec)
_ipcModeWord: [for w, _ in _ipcMode {w}]

// ---------------------------------------------------------------------------
// Plan steps: the unified run/check/agent-run/agent-check/include vocabulary.
// ---------------------------------------------------------------------------

// One flat plan step: exactly ONE intent keyword (run / check / agent-run /
// agent-check / include) carrying prose, plus an inline Op (verb + modifiers).
// Exactly-one-keyword is the discriminated-union idiom — each arm requires its
// keyword and forbids the other four via _|_. Each arm EMBEDS the closed #Op,
// so the Op modifier field set is now CLOSED too (an unknown key is a typo).
// Op verb-exclusivity (Kind()) stays a Go per-entity check; CUE closes the
// field set and types every field. A PLUGIN verb is authored as generic sugar —
// `<word>: <input>` — which the parse-time desugar rewrites into the internal
// plugin/plugin_input form BEFORE this def validates the step, so a plugin
// word never appears here: core #Op carries no per-plugin fields (each
// plugin's input def, served over Describe, validates its own map).
// Every arm also forbids the runtime-derived venue/intent_do (stamped post-decode,
// never authored — see #Op). Only the `check` arm takes `on:` (D-VERB-3, D-CHK-3): where a
// check runs is a property of a check, so every other arm refuses it.
#Step:
	{#Op, run: string & !="", check?: _|_, "agent-run"?: _|_, "agent-check"?: _|_, include?: _|_, venue?: _|_, intent_do?: _|_, on?: _|_} |
	{#Op, check: string & !="", run?: _|_, "agent-run"?: _|_, "agent-check"?: _|_, include?: _|_, venue?: _|_, intent_do?: _|_} |
	{#Op, "agent-run": string & !="", run?: _|_, check?: _|_, "agent-check"?: _|_, include?: _|_, venue?: _|_, intent_do?: _|_, on?: _|_} |
	{#Op, "agent-check": string & !="", run?: _|_, check?: _|_, "agent-run"?: _|_, include?: _|_, venue?: _|_, intent_do?: _|_, on?: _|_} |
	{#Op, include: string & !="", run?: _|_, check?: _|_, "agent-run"?: _|_, "agent-check"?: _|_, venue?: _|_, intent_do?: _|_, on?: _|_} @go(-) // gengotypes: hand-written Step (spec/union_types.go) embeds the generated Op

// D-IR-2: an install step declares its idempotence: `creates` or `unless`. A pull command
// carries the same guard (D-PULL-1).
#GuardAlt: {
	creates: {creates!: #AbsPath}
	unless:  {unless!: #Text}
}
#Guard: or([for _, a in #GuardAlt {a}])

// #CheckOn — where a check runs, and one entry of a candy's `on:` (DESIGN.cue #CheckOnAlt, D-CHK-1,
// D-VERB-3): `host` runs in the host venue and realizes nothing; `node` names a box, or a `pod`,
// `vm` or created `kubernetes` node, which `charly check run <candy>` realizes as the check
// instance `check-<entry>` (D-CHK-2). Exactly one arm, closed. That a `node` resolves to a
// top-level node charly creates is D-VAL-20, the check plugin's rule: it needs the whole project.
#CheckOnAlt: {
	host: {host!: {}}
	node: {node!: #Ref}
} @go(-) // gengotypes: the arm table is CUE-only; the Go shape is the hand-written CheckOn
#CheckOn: or([for _, a in #CheckOnAlt {a}]) @go(-) // gengotypes: hand-written CheckOn (spec/union_types.go)

// #CheckOnSet — a candy's `on:`: the entries its checks run on, none named twice (D-CHK-1).
#CheckOnSet: [...#CheckOn] & list.UniqueItems()

// #NameSet — names, none twice (D-NEST-4). A pull command's `after:` is the services it waits for.
#NameSet: [...#Name] & list.UniqueItems()

// #Op is the unified operation vocabulary (Go: charly/checkspec.go Op) AFTER
// the parse-time desugar: the builtin install verbs + the genuinely SHARED step
// modifiers + the internal plugin/plugin_input pair every plugin-verb sugar key
// desugars into. CLOSED: an unknown key on the desugared step is a typo (a
// plugin word never reaches this def — the desugar consumed it). Per-verb
// fields live in each plugin's own input def, served over Describe.
#Op: {
	// --- verb discriminators (exactly one set; Go Kind() enforces) ---
	mkdir?:          string
	copy?:           string
	write?:          string
	link?:           string
	download?:       string
	setcap?:         string
	build?:          string
	// config — the CONFIG-RENDER verb: `config: <dest-path>` renders a config
	// file from the candy's declared values. Unlike write:, config SUBSTITUTES
	// ${VAR} refs in content: at generate time (candy var: ∪ auto-exports;
	// unresolved refs fail `charly box validate`). Rendered bytes are staged
	// content-addressed and delivered via COPY — no shell, exactly the write:
	// safety contract (substitution happens in the generator, never bash).
	// validate: names a vendored CUE format schema the rendered file must satisfy.
	config?:         string
	// plugin — the generic PLUGIN-VERB discriminator, INTERNAL-ONLY: the
	// parse-time desugar rewrites every authored `<word>: <input>` sugar key
	// into this plugin/plugin_input pair, and authoring plugin:/plugin_input:
	// directly in a step is a hard load error (run: charly migrate). The pair
	// stays on #Op because it is the wire/label form (the desugared tree this
	// def validates, the ai.opencharly.description JSON) and the Go dispatch
	// surface (providerRegistry.ResolveVerb). plugin_input is validated by the
	// PLUGIN's own served CUE schema (not base #Op).
	plugin?: string

	// --- shared modifiers ---
	id?:          string @go(ID)
	description?: string
	skip?:        bool
	timeout?:     #Duration
	// stage — the shared STAGE-GROUPING step modifier (Cutover C task 3): a bed's
	// plan step may declare the stage it belongs to. When a bed carries stages,
	// the check walk groups steps by stage and executes the stage groups in
	// first-seen order; within a stage, steps on DIFFERENT members run as
	// INDEPENDENT Runner instances CONCURRENTLY (A4 — never share one Runner),
	// same-member steps keep authored order. Dot-free: '.' is reserved (like
	// deployment keys, dotted-path addressing). All-or-nothing per bed: if any
	// step of a bed carries stage:, every step of that bed must (validated at
	// load).
	stage?:       string & =~"^[^.]+$"
	// command — INTERNAL-ONLY rehydration target (never authored): the `command`
	// plugin verb's INSTALL-EMIT copies plugin_input.command here for emitCmd
	// (build) / renderOpCommand (deploy). Authored `command:` on a step IS the
	// command plugin's sugar key (scalar = the primary shorthand), consumed by
	// the parse-time desugar before this def validates; the wl/libvirt argv
	// moved into those plugins' own input defs.
	command?: string
	context?: [...#Context]
	// `pod:` (per-step container venue) is RETIRED — a step's execution venue is
	// derived ENTIRELY from its position in the deploy tree (flattenVenuesByPosition
	// → Op.venue, yaml:"-"). Authoring it is a closed-schema rejection (run:
	// charly migrate).
	depends_on?: [...string] @go(DependsOn)
	// plugin_input — generic params for a `plugin:` verb. Opaque to base #Op
	// (accepts any shape); the plugin's own spliced CUE schema validates it.
	plugin_input?: #Opaque @go(PluginInput,type=map[string]any) // S10 — foreign-owned: the plugin own spliced schema validates it

	// --- install/build modifiers ---
	run_as?:  string @go(RunAs)
	to?:      string
	target?:  string
	caps?:    string
	content?: string
	extract?: or(_extractPolicyWord)
	extract_include?: [...string] @go(ExtractInclude)
	// unless_exists — capability GATE for an install step: when the named path already
	// exists in the image, the step is a no-op. It exists because a plan step has no
	// build-time distro filter (`exclude_distro:` is read by the CHECK runner, never by
	// the emitter), so a candy whose artifact is supplied by the distro package on SOME
	// distros and by an upstream archive on the rest had no declarative way to express
	// "fetch only where the package did not already provide this". Without it the only
	// recourse was to abandon the verb and hand-roll `curl`, which silently forfeits what
	// the verb provides: the content-addressed /tmp/downloads cache, the atomic .part
	// rename, and `cache:` mounts. Detection rather than a distro name, so any distro that
	// later gains the package is picked up with no edit.
	unless_exists?: string & !="" @go(UnlessExists)
	strip_components?: int & >=0 @go(StripComponents,type=int)
	uninstall?: [...string]
	comment?: string
	cache?: [...string]
	env?: #StrMap

	// --- step modifiers ---
	eventually?:      #Duration
	retry_interval?:  #Duration @go(RetryInterval)
	// on — where a CHECK runs (D-VERB-3, D-CHK-3): absent, in the root of each entry's check
	// instance; `{host: {}}`, the host venue; `{node: <ref>}`, only in the check instance that is
	// that node or holds it as an inner or beside node, in that node's venue there. #Step admits it
	// on the `check` arm alone. A pointer, so an absent `on:` stays out of the description label.
	on?: #CheckOn @go(On,type=*CheckOn)
	tag?: [...string]

	// Origin is populated at collection time (candy:<name>/box:<name>/deploy-*),
	// NEVER authored (Go yaml:"-"), but it TRAVELS in the ai.opencharly.description
	// OCI-label JSON (Go json:"origin") — so the generated spec.Op MUST carry it
	// for a faithful drop-in (do NOT @go(-) it). gengotypes emits
	// `json:"origin,omitempty"`, matching the hand tag.
	origin?: string @go(Origin)

	// venue + intent_do are RUNTIME-DERIVED, never authored: venue is stamped
	// from a step's deploy-tree position (flattenVenuesByPosition), intent_do from
	// the enclosing Step's keyword (run→act / check→assert / agent→instruct).
	// They are generated onto the Go struct (the check runner persists them on
	// the Op-by-value passed to runOne / EffectiveDo), but the #Step authoring
	// arms forbid them (`venue?: _|_, intent_do?: _|_`) so authoring either is a
	// closed-schema rejection — exactly the contract the retired `pod:`/`on:`
	// fields enforced. yaml:"-" (never read from YAML); json omits them when
	// empty (the bake-time state, so they never leak into the description label).
	venue?:     string @go(Venue)
	intent_do?: string @go(IntentDo)

	// --- file/copy/write SHARED modifier ---
	// `mode` is the SHARED octal-permission modifier: the copy/write install verbs read
	// Op.Mode at deploy (the external local/vm deploy walk via kit.ParseTaskMode),
	// so it STAYS in #Op. The file-EXCLUSIVE fields (file/exists/owner/group_of/filetype/
	// contains/sha256) LEFT #Op — they are read ONLY by the `file` plugin verb and now live
	// in its #FileInput (candy/plugin-file, with the contains-default semantic
	// reproduced via the candy's decodeContainsList). The state-provision migrator MOVES `mode` into a
	// file step's plugin_input while LEAVING it here for copy/write (the shared-companion
	// pattern, like gid between unix_group and user).
	mode?: string & =~"^0[0-7]{3,4}$"

	// validate — the shared CONFIG-VERB modifier: names a vendored CUE format
	// schema (the egress schema set, e.g. "crabbox-yaml") that the rendered
	// config's bytes are validated against at GENERATE time (R3: the same
	// ValidateEgress machinery the deploy-time writers use). Read only by the
	// config verb — other verbs ignore it. Must be non-empty when set.
	validate?: string & !=""

	// exclude_distro — a SHARED step-level skip filter read by the generic runOne for
	// EVERY verb (skip the step when any image distro tag intersects the list), NOT a
	// package-exclusive field, so it STAYS on #Op. The `package`-exclusive fields
	// (installed/version/package_map) MOVED into #PackageInput when `package` extracted.
	exclude_distro?: [...string] @go(ExcludeDistros)

	// `package`/`installed`/`version`/`package_map` are NOT here — `package` is an
	// extracted plugin verb (plugin: package + #PackageInput, candy/plugin-package).
	// It left #OpVerb/spec.OpVerbs, and installed/version/package_map (read ONLY by the
	// package verb off the step Op) MOVED into #PackageInput with it. The shared
	// `exclude_distro` modifier above is NOT package-exclusive and stays on #Op.
	//
	// `service`/`running`/`enabled` are NOT here — `service` is an extracted plugin
	// verb (plugin: service + #ServiceInput, candy/plugin-service). It left
	// #OpVerb/spec.OpVerbs, and `running`/`enabled` (read ONLY by the service verb off
	// the step Op) MOVED into #ServiceInput with it. `running` was reproduced standalone
	// in #ProcessInput when `process` extracted (process reads its own plugin_input, not
	// #Op), so removing it here leaves process untouched.

	// --- shared assertion matchers (SHARED via matchAll: the command/http probe
	// plugins + every live-verb plugin assert exit_status/stdout/stderr off the
	// marshalled step Op, so they STAY in #Op; verb-exclusive request/input
	// fields live in each plugin's input def) ---
	exit_status?: int @go(ExitStatus,type=*int)
	stdout?:      #MatcherList
	stderr?:      #MatcherList

}

// Matcher operators (validMatcherOps, validate_check.go). A matcher is a scalar
// (implicit equals), or a single-operator map; #MatcherList accepts a single
// matcher OR a list. (The base no longer carries a contains-default list def — that
// shape left with the `file` verb's `contains` field and is now reproduced standalone
// in the file plugin's #FileContains, decoded with the substring default via
// decodeContainsList; no base #Op field uses it anymore.)
#MatchOpMap: {equals: _} | {not_equals: _} | {contains: _} | {not_contains: _} | {matches: _} | {not_matches: _} | {lt: _} | {le: _} | {gt: _} | {ge: _}

#Matcher: (string | bool | number | #MatchOpMap) @go(-) // gengotypes: hand Matcher (spec/union_types.go, ported from checkspec.go)

#MatcherList: (#Matcher | [...#Matcher]) @go(-) // gengotypes: hand MatcherList

// ---------------------------------------------------------------------------
// Build-vocabulary shared shapes (distro formats + builders).
// ---------------------------------------------------------------------------

// A BuildKit cache mount. dst is the absolute in-builder cache path; sharing is
// the BuildKit sharing mode; owned renders a uid/gid-owned cache.
#CacheMount: {
	dst:      string & =~"^/"
	sharing?: *"locked" | or(_sharingWord)
	owned?:   bool
}

// Three-phase template set: prepare → install → cleanup, each with a container
// (Containerfile) and host (shell) rendering. Template bodies are Go
// text/template — strings, never parsed here.
#PhaseSet: {
	prepare?: #PhaseTemplates @go(Prepare,optional=nillable)
	install?: #PhaseTemplates @go(Install,optional=nillable)
	cleanup?: #PhaseTemplates @go(Cleanup,optional=nillable)
}

#PhaseTemplates: {
	// install is the ONE venue-agnostic package-install body (repo setup + key
	// import + package install, written with `&& \` continuations valid in both
	// plain shell and a Dockerfile RUN). FormatPhaseTemplate wraps it per venue:
	// the container venue prepends `RUN {{cacheMounts .CacheMounts}} \`, the host
	// venue runs it as-is. host/container remain as venue-specific OVERRIDES for
	// the prepare/cleanup phases and for any install that genuinely differs by
	// venue (R3: one canonical body, venue applied at render, never two copies).
	install?:   string
	container?: string
	host?:      string
}

// ---------------------------------------------------------------------------
// Cross-kind scalar/ref patterns (R3: one home, referenced everywhere).
// ---------------------------------------------------------------------------

// A lowercase-hyphenated entity name / cross-ref.
#EntityRef: string & =~"^[a-z0-9]+(-[a-z0-9]+)*$" @go(-)

// A candy ref: a lowercase-hyphenated name, optionally namespaced as `<namespace>.<name>`
// (DESIGN D-REF-1), an @github…  git ref, or an @oci://…
// registry ref. Exactly THREE arms — the former `@.+` catch-all admitted every
// scheme, so `@oci:/x` and `@s3://bucket/x` passed the schema and only failed much
// later, as a nonsense git URL (`https://oci://x.git`) with nothing naming the real
// mistake. The two remote arms are the @-prefixed REF-SITE spelling of the SOURCE
// shapes `#GithubRef` / `#OciRef` (candy.cue); CUE's regex-only vocabulary cannot
// interpolate one into the other, so `TestRefGrammarsAgreeWithTheirSourceShapes`
// pins the two spellings to each other and they cannot drift.
#CandyRef: string & =~"^(@github\\.com/[^/]+/[^/]+(/.+)?|@oci://[a-z0-9.-]+(:[0-9]+)?/[a-z0-9._/-]+(:[A-Za-z0-9._-]+)?(@sha256:[a-f0-9]{64})?|[a-z0-9]+(-[a-z0-9]+)*(\\.[a-z0-9]+(-[a-z0-9]+)*)*)$" @go(-)

// A publication (DESIGN D-PUB-1): the host side of one provided endpoint, keyed by the
// endpoint's name in a deployment's `publish:`. A number pins the host port, `auto` leases a
// free one at every realization, and an absent port is derived from the deployment's identity
// within the local document's `port_range` (D-PUB-3). The Go field is the hand union
// *PublicationPort (spec/union_types.go): gengotypes degrades the int|"auto" disjunction to any,
// and nil is the derived form, so an absent port stays absent when the node is written back.
#Publication: {
	port?:   #Port | "auto" @go(Port,type=*PublicationPort)
	address: *"127.0.0.1" | (string & !="")
}

// The host ports derived and `auto` publications are leased from (D-PUB-3): the local
// document's `port_range` (DeployConfig.PortRange), an inclusive range.
#PortRange: {
	from!: #Port @go(,type=int)
	to!:   #Port & >=from @go(,type=int)
}

// How a realized publication got its host port (D-PUB-3): pinned by its number, derived from the
// deployment's identity, or leased by `auto`.
_publicationMode: {
	pinned:  {}
	derived: {}
	auto:    {}
} @vocab(spec)
_publicationModeWord: [for w, _ in _publicationMode {w}]

// A realized publication (D-PUB-3, D-DEP-5): what a deployment's endpoint was published on,
// recorded in STATE, never written back into a document (D-DOC-4).
#PublicationRecord: {
	address!: string & !=""
	port!:    #Port @go(,type=int)
	mode!:    or(_publicationModeWord)
}

// A memory/disk size, e.g. "2G", "8192M", "6.5Gi".
#VmSize: string & =~"^[0-9]+(\\.[0-9]+)?([KMGTP]i?B?)?$" @go(-)

// A container-resource size (SecurityConfig shm_size/memory_*).
#Size: string & =~"^[0-9]+(\\.[0-9]+)?[kKmMgG]?$" @go(-)

// An env entry: KEY=VALUE (value may be empty / contain =).
// A YAML scalar Go decodes into a string (map[string]string / string field):
// yaml.v3 coerces an unquoted int/bool/float to its literal text, so an
// idiomatic `PORT: 8080` is a valid string value. #StrMap is the matching map.
// #VarMap is the ONE declaration of a candy's `var:` shape: NAME (an uppercase
// identifier) to value. Three shapes carry it — #CandyFields.var (what an author
// writes), #BoxMetadata.var and #LabeledDescription.vars (the two resolved carriers) —
// and they must accept exactly the same names, so the predicate lives here once rather
// than being re-typed at each (R2).
#VarMap: {[=~"^[A-Z_][A-Z0-9_]*$"]: #StrVal}

#StrVal: string | number | bool // gengotypes: emits `type StrVal any` — referenced by inline {[string]: #StrVal} maps

#StrMap: ({[string]: #StrVal}) @go(-) // gengotypes: hand StrMap = map[string]string (spec/union_types.go)

// Go time.ParseDuration string (units ns/us/µs/ms/s/m/h), e.g. "30m", "1h30m".
#Duration: string & =~"^[0-9]+(\\.[0-9]+)?(ns|us|µs|ms|s|m|h)([0-9]+(\\.[0-9]+)?(ns|us|µs|ms|s|m|h))*$" @go(-)

// ---------------------------------------------------------------------------
// Container security (SecurityConfig) — shared by box / candy / deploy / sidecar.
// ---------------------------------------------------------------------------
#Security: {
	privileged?: bool
	cgroupns?:   or(_cgroupNSWord) @go(CgroupNS)
	cap_add?: [...string] @go(CapAdd)
	devices?: [...string]
	security_opt?: [...string] @go(SecurityOpt)
	ipc_mode?: or(_ipcModeWord) @go(IpcMode)
	shm_size?: #Size                                 @go(ShmSize)
	group_add?: [...string] @go(GroupAdd)
	mount?: [...string] @go(Mounts)
	memory_max?:      #Size @go(MemoryMax)
	memory_high?:     #Size @go(MemoryHigh)
	memory_swap_max?: #Size @go(MemorySwapMax)
	cpus?:            string & =~"^[0-9]+(\\.[0-9]+)?$"
}

// ---------------------------------------------------------------------------
// Shell-rc config (ShellConfig/ShellSpec) — shared by box + candy. CLOSED: the
// Go UnmarshalYAML rejects any key outside the 4 intrinsic + 4 shell names.
// ---------------------------------------------------------------------------
#Shell: {
	init?: string
	path_append?: [...string] @go(PathAppend)
	path?:     string
	priority?: int @go(,type=int)
	bash?:     #ShellSpec @go(Bash,optional=nillable)
	zsh?:      #ShellSpec @go(Zsh,optional=nillable)
	fish?:     #ShellSpec @go(Fish,optional=nillable)
	sh?:       #ShellSpec @go(Sh,optional=nillable)
}
#ShellSpec: {
	init?: string
	path_append?: [...string] @go(PathAppend)
	path?: string
}

// ---------------------------------------------------------------------------
// Calamares package surface (PackageItem/DistroPackages/AURPackages) — the candy
// package surface. `repo` is the genuine typed-open passthrough (#RepoBlock).
// ---------------------------------------------------------------------------
// bare scalar shorthand XOR object form.
#PackageItem: ((string & !="") | {
		name:         string & !=""
		description?: string & !=""
}) @go(-) // gengotypes: hand PackageItem (spec/union_types.go)
#DistroPackages: {
	package?: [...#PackageItem]
	copr?: [...(string & !="")]
	repo?: [...#RepoBlock]
	exclude?: [...(string & !="")]
	option?: [...(string & !="")] @go(Options)
	module?: [...(string & !="")]
	aur?: #AUR @go(AUR,optional=nillable)
}
#AUR: {
	package?: [...#PackageItem]
	option?: [...(string & !="")] @go(Options)
}

// Free-form per-distro upstream-repo block: `name` is load-bearing (the only
// key any code requires), the rest pass through verbatim to install templates.
#RepoBlock: #Opaque & {name: string & !=""} @go(-) // S10 — foreign-owned: the rest pass through verbatim to install templates. The Go side is a hand-written ALIAS (`type RepoBlock = map[string]any` in spec/scalar_aliases.go), so `[]RepoBlock` IS `[]map[string]any` for toMapSlice / template rendering.

// install_opts gates (deploy.go InstallOptsConfig) — shared by local + deploy.
#InstallOpts: {
	with_service?:       bool @go(WithServices)
	allow_repo_changes?: bool @go(AllowRepoChanges)
	allow_root_tasks?:   bool @go(AllowRootTasks)
	skip_incompatible?:  bool @go(SkipIncompatible)
	verify?:             bool
	builder_image?:      string & !="" @go(BuilderImage)
}

// #VmSnapshotPolicy — the check-bed snapshot-anchoring policy (§5.3.1). Extends
// the existing from_snapshot: (boot from a backing chain) with capture-and-reset
// semantics for check runs: capture at install finalize (on_finalize), revert
// before every check run (reset_before_check), optionally quiesced (consistent),
// internal or external mode, keep_venue for batch loops, and force_stop for a
// keeper guest that ignores ACPI.
#VmSnapshotPolicy: {
	on_finalize?:        string & !="" @go(OnFinalize)
	reset_before_check?: string & !="" @go(ResetBeforeCheck)
	mode?:               *"internal" | "external" @go(Mode)
	consistent?:         bool @go(Consistent)
	keep_venue?:         bool @go(KeepVenue)
	// force_stop: stop the keeper with a FORCE stop (kill the domain process)
	// rather than a graceful ACPI shutdown, when the finalize releases the venue
	// lock. A desktop guest can ignore ACPI past the stop grace — measured: an
	// Omarchy keeper was still running after the full 3m cap and needed the force
	// path — and the venue stays KEPT either way, because a force stop releases
	// the process, not the domain definition. The finalize falls back to a force
	// stop when the graceful one fails, so declaring this is about intent and
	// time, not about being unstuck.
	force_stop?:         bool @go(ForceStop)
}

// --- vocabulary tables (S3) --------------------------------------------------
// Every closed set of words is a table keyed by word, `<x>Word` is derived from it,
// and the enum an author meets is `or(<x>Word)` — so the table and the enum cannot
// disagree and a new word is ONE row here. `@vocab` names the owner (§3.1): these
// sets are compiled into THIS contract module, so the owner is `spec`.
//
// Each table is named after its word when that name is unique in the schema, and
// `<definition><Field>` when it is not; the comment above it names its site.

// #Context
_context: {build: {}, deploy: {}, runtime: {}} @vocab(spec)
_contextWord: [for w, _ in _context {w}]
// #OpVerb
_opVerb: {
	mkdir: {}
	copy: {}
	write: {}
	link: {}
	download: {}
	setcap: {}
	build: {}
	config: {}
	plugin: {}
} @vocab(spec)
_opVerbWord: [for w, _ in _opVerb {w}]
// #CacheMount.sharing
_sharing: {locked: {}, shared: {}, private: {}} @vocab(spec)
_sharingWord: [for w, _ in _sharing {w}]
