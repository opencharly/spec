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

// D-IR-2: an install step declares its idempotence: `creates` or `unless`. A pull command
// carries the same guard (D-PULL-1).
#GuardAlt: {
	creates: {creates!: #AbsPath}
	unless:  {unless!: #Text}
}
#Guard: or([for _, a in #GuardAlt {a}]) @go(-) // gengotypes: hand-written Guard (spec/step.go)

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

#ScalarAlt: {text: string, num: number, flag: bool} @go(-)

// D-VERB-3: a matcher is exactly one comparison (S4); `not` and `json` compose any matcher.
// The Go type is the hand-written spec.Matcher (spec/union_types.go).
#Scalar: or([for _, a in #ScalarAlt {a}])
#MatcherAlt: {
	equals:   {equals!: #Scalar}
	contains: {contains!: #Text}
	matches:  {matches!: #Text}
	not:      {not!: #Matcher}
	json:     {json!: #JsonMatch}
	lt:       {lt!: number}
	le:       {le!: number}
	gt:       {gt!: number}
	ge:       {ge!: number}
} @go(-)
#Matcher: or([for _, a in #MatcherAlt {a}]) @go(-)
#JsonMatch: {path!: #Text, match?: #Matcher} @go(-) // a dotted path; no `match`: the path exists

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
// the YAML decoder (go.yaml.in/yaml/v4) coerces an unquoted int/bool/float to its literal text, so an
// idiomatic `PORT: 8080` is a valid string value. #StrMap is the matching map.
// #VarMap is the ONE declaration of a candy's `var:` shape: NAME (an uppercase
// identifier) to value. Three shapes carry it — #CandyFields.var (what an author
// writes), #BoxMetadata.var and #LabeledDescription.vars (the two resolved carriers) —
// and they must accept exactly the same names, so the predicate lives here once rather
// than being re-typed at each (R2).
#VarMap: {[=~"^[A-Z_][A-Z0-9_]*$"]: #StrVal}

// S4 (D-PAT-1): a scalar is one row of this table — text, a number, or a flag — and #StrVal is
// the union of the rows, never the disjunction written out.
#ScalarAlt: {text: string, num: number, flag: bool}
#StrVal: or([for _, a in #ScalarAlt {a}]) // gengotypes: emits `type StrVal any` — referenced by inline {[string]: #StrVal} maps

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
// #CacheMount.sharing
_sharing: {locked: {}, shared: {}, private: {}} @vocab(spec)
_sharingWord: [for w, _ in _sharing {w}]
