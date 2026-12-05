package schema

// CUE schema for the `candy` kind. #Candy validates ONE candy entity (the value
// under `candy:` in a kind-keyed candy charly.yml). CLOSED (an unknown top-level
// key is a typo) — this replaces the Go UnmarshalYAML known-field typo guard
// (sdk/loaderkit candyKnownFields, relocated from charly/layers.go in K-wave 2 cone R1 A2).
// Every key in candyKnownFields is modeled.
// Shared defs (#Step/#Security/#Shell/#EntityRef/#CandyRef/#PackageItem/
// #DistroPackages) come from 00_common.cue. Source of truth: charly/layers.go
// CandyYAML + its sub-types (VolumeYAML, AliasYAML, ExtractYAML,
// DataYAML, RouteYAML, EnvDependency, MCPServerYAML, SecretYAML, HooksConfig,
// CandyArtifact, CandyCapabilities, LocalPkgMap, ServiceEntry).

#Candy: {
	// --- identity (required: ADE mandates name+description+plan) ---
	name?:       #EntityRef
	description: string & !=""
	plan?: [...#Step]
	// on — the deployments this candy's checks run on, each realized as a check instance by
	// `charly check run <candy>` (D-CHK-1, D-CHK-2). Optional (D-VAL-1): a candy without it is
	// checked by the stacks that compose it.
	on?: #CheckOnSet

	// --- maturity / engine ---
	status?: *"testing" | or(_candyStatusWord)
	// engine — a candy's required run engine; per-image resolution walks the
	// candy chain (engine.go ResolveBoxEngine) and cross-candy conflicts are a
	// validate error. RETAINED by the schema-compaction consumer audit.
	// The engine vocabulary is #EngineName (schema/engine.cue) — one source shared
	// by every authored engine field, so a new engine (containerd) lands once.
	engine?: #EngineName
	// `from:` is NOT a candy field — EDGE-INHERIT cutover D: a candy: node carrying
	// `base:` or `from:` is a full IMAGE (#Box, the former box:), routed there by the
	// loader; a LAYER fragment has neither. So `from:` lives only on #Box.
	reboot?: bool

	// --- composition ---
	candy?: [...#CandyRef]
	require?: [...#CandyRef]
	// need/use — the authored capability-ask surface (§8): what this candy MUST be given and what
	// it CAN be given, one entry per capability type. #Need/#Use/#CandyNeed/#CandyUse are the §8
	// table's own shapes (schema/capability.cue, ported from DESIGN.cue:506-524); a candy's
	// `parameter:` entry additionally carries `one_of` (D-SCH-7), which is why the candy shape is
	// #CandyNeed rather than #Need.
	need?: #CandyNeed @go(Need,optional=nillable)
	use?:  #CandyUse @go(Use,optional=nillable)
	// provide — the authored capability-SET surface (§8), the mirror of need/use: DESIGN.md:572
	// spells the form as `provide: {<type>: {<name>: <attributes>}}` and :567 says "this node SETS
	// it". #Provide is the §8 table's own shape (schema/capability.cue), derived from the same
	// `_capability` rows that give #Need and #Use, so the three cannot drift.
	//
	// THE LEGACY MAPS ARE A BOUNDED WINDOW, NOT A SECOND SURFACE. env_provide / mcp_provide /
	// agent_provide predate this key; they stay accepted only until the authored sites listed on
	// spec#368 have migrated, and the guards below refuse any manifest that provides ONE capability
	// through both, so the duplication cannot GROW while it shrinks. Delete the legacy keys when
	// that count is 0.
	provide?: #Provide @go(Provide,optional=nillable)

	// D-CAP-2/C4: one provide surface PER CAPABILITY ROW. A guard pairs a legacy map with the
	// `provide:` row that carries the same capability, so a node may hold a legacy map beside a
	// `provide:` that provides something ELSE (a `port:` list's `provide.endpoint` rows beside
	// `env_provide`) — that is not a duplicate. The pairs follow the capability table
	// (schema/capability.cue): `env_provide` is `provide.env`; `mcp_provide` is a `provide.endpoint`
	// entry with `protocol: "mcp"`; `agent_provide` has no `provide` row, so nothing duplicates it.
	// The field NAME is the message: CUE reports it in the conflict, so the author sees the rule and
	// the issue that closes the window rather than a bare `_|_` literal.
	let _mcpEndpoints = [if provide != _|_ if provide.endpoint != _|_ for _, e in provide.endpoint if e.protocol != _|_ if e.protocol == "mcp" {e}]
	if provide != _|_ if provide.env != _|_ && env_provide != _|_ {
		"author provide.env or env_provide for an env capability, never both (spec#368)": string & 1
	}
	if mcp_provide != _|_ && len(_mcpEndpoints) > 0 {
		"author an mcp provide.endpoint or mcp_provide, never both (spec#368)": string & 1
	}
	// bake_plugin — the OUT-OF-TREE plugin candies whose pre-built provider binary
	// this candy BAKES into every composing image at /usr/lib/charly/plugins/, so a
	// DEPLOYED container (no candy source, no go toolchain) can run an external plugin
	// its in-container charly needs at runtime — e.g. charly-mcp bakes plugin-mcp so
	// `charly mcp serve` resolves the external `mcp` command in-container. The S0
	// baked-plugin BUILD-side seam, the deploy-time counterpart of resolvePluginBinary's
	// bakedPluginBinary fallback (plugin_loader.go). See generate.go emitBakedPlugins.
	bake_plugin?: [...#CandyRef] @go(BakePlugin)
	requires_capability?: [...(string & !="")] @go(RequiresCapability)
	capability?: #CandyCapability @go(Capability,optional=nillable)

	// plugin — declaring this block makes the candy a PLUGIN: it provides
	// reserved-word Providers (built-in OR out-of-tree). The candy is otherwise
	// authored, validated, built, deployed, and checked like any candy (R3 — one
	// authoring surface). See provider.go / plugin_loader.go.
	plugin?: #Plugin @go(Plugin,optional=nillable)

	// external_builder — the reserved word of an EXTERNAL builder plugin
	// (`builder:<word>`, an out-of-tree grpcProvider) this candy SELECTS to produce
	// a multi-stage build artifact. At image build the generator resolves the word,
	// Invokes the provider's OpResolve, and splices the returned BuilderResolveReply
	// (the FROM…AS stage pre-main-FROM + the COPY --from artifacts post-main-FROM).
	// The build-time BUILDER leg — the counterpart of a `run:` step's `plugin:` verb
	// (the STEP leg). A builtin builder (pixi/cargo/npm/aur) is selected by detection
	// files, NOT this field. See generate.go emitExternalBuilderStages.
	external_builder?: string & !="" @go(ExternalBuilder)

	// --- harness skill trees (authored content) ---
	// skills — the repo-relative SKILL TREES this candy DECLARES, each holding one entry per name:
	// <tree>/<name>/SKILL.md plus references/<stem>.md. DEFAULT [".agents/skills"] — the
	// Agent-Skills standard location, so a repo whose skills live there declares nothing. It is the
	// ONE place the marketplace generator (candy/plugin-marketplace) and the docs projection
	// (candy/plugin-docs) look for a skill's body, and it is what makes a sibling `skill:` node's
	// description:/content:/references: omittable: the node keeps the ROUTING metadata
	// (family/owner/triggers/category), the file keeps the prose. See schema/skill.cue.
	//
	// An `agent`-type node is a SUB-AGENT DEFINITION, not a skill, and this list does NOT govern it:
	// its body is always authored at `.agents/agents/<name>.md`. So a mixed repo — skills under a
	// declared tree, agents under `.agents/agents` — is the legal shape, not a half-move.
	//
	// The version of record is NOT in this file: it is the github ref that fetched this repo — the
	// marketplace refs list's pin, or a consumer's `candy:` list. Nothing is fetched at authoring
	// time; the generator reads the tree from the checkout it already has. See
	// /charly-internals:marketplace.
	skills?: [...(string & !="")] @go(Skills)

	// --- runtime env / local vars / PATH ---
	// env forbids PATH (validate.go: use path_append instead). Values are
	// Go-coerced scalars (#StrVal) — an unquoted `PORT: 8080` is a string. The Go
	// field is map[string]string (yaml.v3 coerces the scalar), so pin the shape
	// (gengotypes degrades the #StrVal value to `any`).
	env?: {PATH?: _|_, [string]: #StrVal} @go(Env,type=map[string]string)
	// var: Go field is `Vars map[string]string`; gengotypes degrades the
	// pattern-keyed map to an empty struct, so pin name + shape.
	var?: #VarMap @go(Vars,type=map[string]string)
	path_append?: [...(string & !="")] @go(PathAppend)

	// --- package surface (Calamares-aligned) ---
	package?: [...#PackageItem]
	distro?: {[string]: #DistroPackages} @go(Distro,type=map[string]*DistroPackages)
	// packaging — the native-package metadata for this candy: the SINGLE source
	// of truth the `charly generate-packages` plugin (sdk/packagekit) reads to
	// build distro packages (deb/rpm/archlinux/msix). Any candy may
	// declare it (kind-blind); the charly candy's charly.yml carries the real
	// section. Replaces the old `localpkg:` source-dir map — the plugin builds
	// from the released binary + plugins, not from a bundled source tree.
	packaging?: #Packaging @go(Packaging,optional=nillable)

	// --- networking / routing ---
	// A candy's ports are its provided endpoints (`provide: {endpoint: …}`, D-CAP-8); a
	// deployment publishes them by name (D-PUB-1).
	port_relay?: [...#Port] @go(PortRelay,type=[]int)
	route?: #CandyRoute @go(Route,optional=nillable)

	// --- services / volumes / aliases / extract / data ---
	service?: [...#CandyService]
	volume?: [...#CandyVolume]
	alias?: [...#CandyAlias]
	extract?: [...#CandyExtract]
	data?: [...#CandyData]

	// --- security / hooks ---
	// (the candy-level `libvirt:` raw-XML-snippet field was removed — zero live Go
	// consumers, retired alongside the box-level libvirt hard-cutover; migrated
	// away by candy/plugin-migrate's stripCandyLibvirtField. The paired `kind: vm`
	// entity's OWN `libvirt: {...}` domain config, sdk/schema/vm.cue #Vm.libvirt,
	// is unrelated and unaffected.)
	security?: #Security @go(Security,optional=nillable)
	hook?: #CandyHook @go(Hook,optional=nillable)

	// --- env/secret/mcp dependency + provides surface ---
	// All six env/secret/mcp dependency lists decode into the ONE Go type
	// []EnvDependency (pinned via @go(...,type=[]EnvDependency)); the per-context
	// CUE refinements (env-var name regex; the charly/ secret-key prefix) only
	// TIGHTEN validation — they don't change the emitted Go type (an inline
	// `#EnvDependency & {…}` would otherwise make gengotypes emit an anonymous
	// struct). mcp_* keep the base shape (an MCP server name is not env-var-
	// constrained).
	env_provide?: #StrMap @go(EnvProvides)
	env_require?: [...(#EnvDependency & {name: string & =~"^[A-Za-z_][A-Za-z0-9_]*$"})] @go(EnvRequire,type=[]EnvDependency)
	env_accept?: [...(#EnvDependency & {name: string & =~"^[A-Za-z_][A-Za-z0-9_]*$"})] @go(EnvAccept,type=[]EnvDependency)
	secret_accept?: [...(#EnvDependency & {name: string & =~"^[A-Za-z_][A-Za-z0-9_]*$", key?: string & =~"^charly/[a-z0-9][a-z0-9-]*/[a-z0-9][a-z0-9_-]*$"})] @go(SecretAccept,type=[]EnvDependency)
	secret_require?: [...(#EnvDependency & {name: string & =~"^[A-Za-z_][A-Za-z0-9_]*$", key?: string & =~"^charly/[a-z0-9][a-z0-9-]*/[a-z0-9][a-z0-9_-]*$"})] @go(SecretRequire,type=[]EnvDependency)
	mcp_provide?: [...#CandyMCPProvide] @go(MCPProvide)
	agent_provide?: [...#AgentRuntimeCapability] @go(AgentProvide)
	// terminal_profile keeps the authored-key convention: every collection-
	// holding authored key in this block is singular (env_provide, mcp_provide,
	// agent_provide, …). The baked wire/label shape is the PLURAL
	// `terminal_profiles` (schema/boxmetadata.cue; spec.LabelTerminalProfiles
	// "ai.opencharly.terminal_profiles") — a key burned into built images, so
	// the singular-authored ↔ plural-wire mapping is deliberate and stable,
	// not a typo to "align" (renaming either side is a format change).
	terminal_profile?: {[string]: #TerminalProfile} @go(TerminalProfiles,type=map[string]TerminalProfile)
	mcp_require?: [...#EnvDependency] @go(MCPRequire)
	mcp_accept?: [...#EnvDependency] @go(MCPAccept)
	secret?: [...#CandySecret] @go(SecretYAML)

	// --- shell init (same shape as box shell) ---
	shell?: #Shell @go(Shell,optional=nillable)

	// --- operator-facing artifacts ---
	artifact?: [...#CandyArtifact]
}

// ---------------------------------------------------------------------------
// Candy sub-shapes (#Candy-prefixed to avoid cross-kind collisions). Each CLOSED.
// ---------------------------------------------------------------------------

// #Packaging — the native-package metadata section (candy `packaging:`), DESIGN
// D-CANDY-6: the common fields (name/description/maintainer/…), what core itself
// needs per package format (`depend`, keyed by the charly package formats
// deb/rpm/pac/apk), one `variant` per package of the family, and a per-format map
// (`formats.<fmt>`, keyed by the nFPM format names) for the format-only metadata.
// CLOSED.
#Packaging: {
	name:        string & !=""
	description: string & !=""
	maintainer:  string & !=""
	homepage?:   string & !=""
	license?:    string & !=""
	section?:    string & !=""
	priority?:   string & !=""
	// depend — the OS packages core itself needs, per charly package format
	// (the build-format words rpm/deb/pac/apk; any other key is rejected). A plugin's packages never appear here: they enter a
	// variant's package through the plugins the variant lists (D-CANDY-6).
	depend?: {[or(_buildFormatWord)]: [...(string & !="")]} @go(Depend,type=map[string][]string)
	// variant — one package of the family per entry (D-CANDY-6). The variant keyed
	// by `name` is the package of that name; every other variant `<v>` is the
	// package `<name>-<v>`. No variant may be named `default` (D-DEF-4): the key is
	// rejected.
	variant?: {[!="default"]: #PackagingVariant} @go(Variant,type=map[string]*PackagingVariant)
	// formats — per-format (nFPM name) metadata that is not a dependency.
	formats?: {[string]: #PackagingFormat} @go(Formats,type=map[string]*PackagingFormat)
	// systemd — non-autostarting systemd units shipped in the package (system + user
	// scope). Rendered to /usr/lib/systemd/{system,user}/<name>.service. NEVER enabled
	// at install (no post-install enable script; optional preset files, see §3.3).
	systemd?: [...#PackagingSystemdUnit] @go(Systemd,type=[]*PackagingSystemdUnit)
}

// #PackagingVariant — one package of the family (D-CANDY-6). Its dependencies are
// the format's `depend` plus the union of the `package:` of every plugin either
// list names, never a transcribed list.
#PackagingVariant: {
	description: string & !=""
	// plugin — the plugin words this variant ships at /usr/lib/charly/plugins/.
	plugin?: [...(string & !="")] @go(Plugin)
	// depend — plugin words whose packages this variant needs without shipping the
	// plugin (a plugin compiled into core).
	depend?: [...(string & !="")] @go(Depend)
}

// #PackagingFormat — per-format (nFPM name) packaging metadata.
#PackagingFormat: {
	// optdepends — the Arch `optdepend = <pkg>: <desc>` map (nFPM does not emit
	// optdepends; sdk/packagekit post-processes the .pkg.tar.zst to inject them).
	optdepends?: {[string]: string} @go(OptDepends,type=map[string]string)
	recommends?: [...(string & !="")]
	suggests?:   [...(string & !="")]
	// publisher — the msix Publisher display name (msix-specific).
	publisher?: string & !="" @go(Publisher)
	// properties — the msix Properties (msix-specific).
	properties?: {[string]: string} @go(Properties,type=map[string]string)
}

// #PackagingSystemdUnit — one systemd unit shipped in the package (system or
// user scope). Rendered to /usr/lib/systemd/{system,user}/<name>.service. The
// unit is INSTALLED but NEVER enabled at install (no post-install enable
// script; optional preset files, see §3.3) — the operator starts it on demand
// with `systemctl start <name>` / `systemctl --user start <name>`.
#PackagingSystemdUnit: {
	name:        string & !=""
	scope:       or(_packagingSystemdUnitScopeWord)
	exec:        string & !=""
	description?: string & !=""
	restart?:    or(_packagingSystemdUnitRestartWord)
	after?:      [...(string & !="")]
	wants?:      [...(string & !="")]
	environment?: {[string]: string} @go(Environment,type=map[string]string)
	working_directory?: string & !=""
}

// ServiceEntry (spec). use_packaged XOR exec is a Go cross-field
// rule (mixed-entry polymorphism allows the SAME name twice: one packaged form,
// one exec form) — neither is required at the CUE layer.
#CandyService: {
	name:          string & !=""
	use_packaged?: string & !="" @go(UsePackaged)
	exec?:         string & !=""
	// distro restricts this entry to the named distros — a bare distro name
	// ("debian") or a versioned tag ("debian:13"). Empty = every distro (the
	// backward-compatible default). The service analogue of a check step's
	// exclude_distros: — it lets ONE candy carry per-distro-DIVERGENT packaged
	// units / exec daemons (the modular virtqemud.socket + virtnetworkd.socket
	// on Fedora/Arch vs the monolithic libvirtd.socket on Debian/Ubuntu, whose
	// libvirt is built without the split daemons) WITHOUT a <name>-host sibling
	// candy (CLAUDE.md "Init-system polymorphism"; R3). Filtered at render time
	// against the target distro tag chain (compileServiceSteps + generate.go).
	distro?: [...(string & !="")]
	env?:               #StrMap
	restart?:           or(_candyServiceRestartWord)
	working_directory?: string & !="" @go(WorkingDirectory)
	user?:              string & !=""
	after?: [...(string & !="")]
	before?: [...(string & !="")]
	wanted_by?: [...(string & !="")] @go(WantedBy)
	stdout?:       string & !=""         // "journal" | "none" | "file:<path>"
	stop_timeout?: (string & !="") | int @go(StopTimeout,type=string) // "20s" or an unquoted 20 (Go-coerced; Go field is string)
	scope?:        or(_candyServiceScopeWord)
	enable?:       bool
	// exec_start_pre / exec_start_post — ordered hook commands run around a CUSTOM
	// (exec:) entry's own start, rendered by the init system's service_template
	// (systemd: ExecStartPre= / ExecStartPost= lines, emitted in authored order).
	// They exist for guards belonging to the SERVICE's lifecycle rather than to the
	// install timeline: a plan step runs ONCE, at deploy, whereas a pre-start hook
	// re-asserts a host precondition on EVERY start (a restart included), and a
	// post-start hook is the only place a guard runs ALONGSIDE the daemon it
	// guards — the sole vantage from which that daemon's own socket/API is
	// reachable. Both are init-supervised, so a failure surfaces in the unit's
	// status instead of being swallowed; prefix a command with "-" for systemd's
	// ignore-failure semantics.
	// Canonical consumer: candy/k3s-server (the cgroup cpuset-delegation assertion
	// and the CRD-establishment wedge heal).
	exec_start_pre?: [...(string & !="")] @go(ExecStartPre)
	exec_start_post?: [...(string & !="")] @go(ExecStartPost)
	overrides?: #CandyServiceOverrides @go(Overrides,optional=nillable)
	kind?:         or(_candyServiceKindWord)
	event?:        string & !="" @go(Events)
	auto_start?:   bool          @go(AutoStart,type=*bool)
	start_retry?:  int & >=0     @go(StartRetries,type=int)
	start_sec?:    int & >=0     @go(StartSecs,type=int)
	stop_signal?:  string & !="" @go(StopSignal)
	exit_code?:    string & !="" @go(ExitCode)
	priority?:     int           @go(,type=int)

	// ---- Portable lifecycle fields -------------------------------------------
	// Every field below is expressible by at least TWO of the three init systems.
	// That is the admission rule: a field only one init can honour belongs in
	// unit_options: instead, where it is named as that init's own.
	//
	// type — systemd Type=; supervisord approximates oneshot with startsecs=0;
	// OpenRC distinguishes forking via command_background.
	type?: or(_candyServiceTypeWord) @go(Type)
	// requires — a HARD dependency, distinct from after:'s ordering. systemd
	// Requires=; OpenRC depend(){ need … }, which its template already emits for
	// localmount. supervisord has no equivalent and ignores it.
	requires?: [...(string & !="")] @go(Requires)
	// restart_sec — delay before a restart. systemd RestartSec=; OpenRC
	// --respawn-delay. Accepts "5s" or a bare 5 (Go-coerced; the Go field is string,
	// matching stop_timeout's shape).
	restart_sec?: (string & !="") | int @go(RestartSec,type=string)
	// watchdog_sec — liveness deadline. systemd WatchdogSec=; OpenRC
	// --healthcheck-timer. Requires type: notify on systemd to be meaningful.
	watchdog_sec?: (string & !="") | int @go(WatchdogSec,type=string)

	// unit_options — the ONE escape hatch for init-specific directives, keyed
	// init-name -> directive -> value.
	//
	// It exists so #ServiceRenderContext does not grow a field per init-specific
	// knob. That struct is a kind-AGNOSTIC envelope rendered by every init's
	// template; putting NotifyAccess, Slice, KillMode, RuntimeDirectory and a
	// hardening block into it would make it systemd's typed shape wearing a generic
	// name — the leak the boundary law names. With this map, a FOURTH init needs no
	// schema change, exactly as the openrc init entity needed no Go change.
	//
	// A value may be a scalar or a list; a list emits the directive once per element,
	// which is what systemd expects for repeatable directives such as
	// RuntimeDirectory= or ReadWritePaths=.
	unit_options?: {[string]: {[string]: string | [...string]}} @go(UnitOptions)

	// wait_for — block the service's start until the paths it needs exist.
	//
	// Nine hand-rolled versions of this loop exist in the candy corpus today
	// (labwc, kde-selkies x2, chrome-cdp, wayvnc x3, swaync, waybar, waybar-labwc,
	// sway), each re-deriving the same poll with its own hardcoded timeout — the
	// sleeps and magic numbers R4 forbids. One of them is already wrong: labwc's
	// declares TIMEOUT=30 but sleeps 0.5s per iteration while counting +1, so it
	// actually gives up after 15 seconds. That is the failure mode a hand-rolled
	// loop has and a declared one cannot.
	//
	// Each init lowers this natively — systemd ExecStartPre=, supervisord a
	// rendered pre-exec ahead of the command, OpenRC start_pre() — so the wait is
	// SUPERVISED: a timeout fails the unit and surfaces in its status, instead of a
	// wrapper exiting non-zero and looking like a crash.
	wait_for?: #ServiceWaitFor @go(WaitFor,optional=nillable)
}

// #ServiceWaitFor is a readiness precondition on a service's start.
//
// PATHS only, deliberately. All nine existing loops wait on a filesystem path (a
// Wayland socket, an IPC socket, a lock file); none polls a TCP port. A ports:
// form would need a probe tool the base images do not all carry, so it waits for
// a real second consumer rather than being designed against a hypothetical one.
#ServiceWaitFor: {
	// paths — every path must exist before the service starts. Relative paths are
	// resolved by the init against the service's own working directory, exactly as
	// exec: is.
	//
	// Required, and at least one element: a wait_for with no paths waits for
	// nothing while reading like a guard, which is worse than no guard at all.
	paths!: [_, ...(string & !="")]
	// timeout — how long to wait before failing the start. "30s" or a bare 30,
	// matching stop_timeout's shape. Absent means the init's own default.
	timeout?: (string & !="") | int @go(Timeout,type=string)
}
#CandyServiceOverrides: {
	env?: #StrMap
	after?: [...(string & !="")]
	exec?: string & !=""
}

// VolumeYAML — name is lowercase-hyphen (validateVolume); path may be
// home-relative (~/…) or absolute, so not anchored to /.
#CandyVolume: {
	name: string & =~"^[a-z0-9]+(-[a-z0-9]+)*$"
	path: string & !=""
	// sharing: exclusive (default) is one stored directory per deployment instance;
	// shared is one stored directory per box, mounted by every deployment of it (DESIGN D-VOL-1).
	sharing?: or(_volumeSharingWord)
}

// AliasYAML — for a CANDY alias `command` is REQUIRED (validateAliases); the
// box-level #BoxAlias keeps it optional (defaults to name).
#CandyAlias: {
	name:    string & !=""
	command: string & !=""
}

// ExtractYAML — copy a path out of another OCI image into this one. source is
// an image ref; path (in the source image) and dest (in this image) are
// absolute (validateCandyContents).
#CandyExtract: {
	source: string & !=""
	path:   string & =~"^/"
	dest:   string & =~"^/"
}

// DataYAML — stage candy-dir data into a volume at build, provision at deploy.
#CandyData: {
	src:    string & !=""
	volume: string & !=""
	dest?:  string & !=""
}

// EnvDependency (layers.go) — ONE Go type reused for env_require/env_accept,
// secret_accept/secret_require, AND mcp_require/mcp_accept. The hand struct is a
// single SUPERSET {name, description, default, key}; the three former CUE defs
// (#CandyEnvDep/#CandySecretDep/#CandyMCPDep) were distinct only in their
// per-context name regex (env-var name vs mcp-server name) and the secret-only
// `key` override — all of which Go validate.go enforces. gengotypes cannot emit
// THREE shapes for ONE Go type, and a faithful drop-in for []EnvDependency
// requires every usage to carry all four fields (mcp_require's former 2-field
// def is missing default/key), so the three collapse to ONE shared
// #EnvDependency (R3 — one shared abstraction; per-context strictness stays in
// Go).
#EnvDependency: {
	name:        string & !=""
	description: string & !=""
	default?:    string
	key?:        string & !=""
}

// MCPServerYAML — mcp_provide entry exposed to peer containers.
#CandyMCPProvide: {
	name:       string & !=""
	url:        string & !="" @go(URL)
	transport?: *"http" | "sse"
}

// #MCPProvideEntry is a RESOLVED mcp_provide entry — a CandyMCPProvide (the raw baked label
// form) plus the Source deployment it came from. Shared by charly's DEPLOY-time provides
// injection AND the out-of-process mcp CHECK verb (candy/plugin-mcp), which both apply
// PodAwareMCPProvides; it lives in package spec (ONE copy, R3) so it crosses the
// charly/plugin module boundary. Its GetName/GetSource methods satisfy charly's Named
// interface structurally (hand-written behavior, not wire shape).
#MCPProvideEntry: {
	name!:      string @go(Name)
	url!:       string @go(URL)
	transport?: string @go(Transport)
	source!:    string @go(Source)
}

// #EnvProvideEntry is a RESOLVED env-provided entry — the raw authored
// env_provide name→value entry plus the Source deployment it came from. Its
// GetName/GetSource methods satisfy charly's Named interface structurally
// (hand-written behavior, not wire shape).
#EnvProvideEntry: {
	name!:   string @go(Name)
	value!:  string @go(Value)
	source!: string @go(Source)
}

// #ProvidesConfig holds all resolved provides entries in charly.yml.
#ProvidesConfig: {
	env?: [...#EnvProvideEntry] @go(Env)
	mcp?: [...#MCPProvideEntry] @go(MCP)
}

// SecretYAML — a candy-owned secret (target defaults to /run/secrets/<name>).
#CandySecret: {
	name:    string & !=""
	target?: string & !=""
	env?:    string & !=""
}

// HooksConfig — lifecycle hook scripts.
#CandyHook: {
	post_enable?: string & !="" @go(PostEnable)
	pre_remove?:  string & !="" @go(PreRemove)
}

// CandyArtifact — a file the candy publishes back to the operator post-setup.
#CandyArtifact: {
	name:         string & !=""
	path:         string & !=""
	retrieve_to:  string & !="" @go(RetrieveTo)
	mode?:        string & =~"^0[0-7]{3,4}$"
	optional?:    bool
	wait_second?: int & >=0 @go(WaitSeconds,type=int)
	rewrite?: [...#CandyArtifactRewrite]
	// register: an optional NAME-BLIND post-retrieve processing hint (e.g. "kubeconfig") —
	// what to do with the retrieved artifact beyond the generic retrieve/rewrite pipeline,
	// dispatched by a host-side registry keyed on this word (retrieveArtifactsAndK3s /
	// artifactRegisterHandlers). Replaces a hardcoded candy-NAME check
	// (deployHasCandy(candyList, "k3s-server")) with a declaration the candy itself carries,
	// so a future candy needing the same registration need not be named "k3s-server".
	register?: string & !=""
}
#CandyArtifactRewrite: {
	find:     string & !=""
	replace?: string
}

// CandyCapabilities — image-level facts a candy contributes (aggregated at
// resolve time). oci_label is a genuine open string→string passthrough.
#CandyCapability: {
	preserve_user?:         bool          @go(PreserveUser)
	needs_root_after_init?: bool          @go(NeedsRootAfterInit)
	init_system_hint?:      string & !="" @go(InitSystemHint)
	data_only?:             bool          @go(DataOnly)
	oci_label?: {[string]: string} @go(OCILabels)
}

// RouteYAML — generic service-route metadata (traefik / tunnel).
#CandyRoute: {
	host: string & !=""
	port: #Port @go(,type=int)
}

// #Plugin — the candy's plugin declaration. Its presence makes the candy a
// plugin (Go: charly/checkspec.go via the generated Candy.Plugin field, consumed
// by plugin_loader.go). CLOSED.
#Plugin: close({
	// providers: the "<class>:<word>" reserved-word capabilities this plugin
	// serves (e.g. "verb:exampleprobe", "kind:my-thing"). Each is registered into
	// providerRegistry — built-in (init()) or out-of-tree (gRPC).
	providers!: [...#PluginCapability]
	// source: WHERE THIS PLUGIN'S PROVIDER COMES FROM — a git module
	// (github.com/org/repo[/sub], #GithubRef) fetched via the @github resolver and
	// built on the host into a provider binary, or a registry artifact
	// (oci://…, #OciRef) fetched prebuilt for the consumer's platform and connected
	// with no source checkout and no Go toolchain. REQUIRED: every plugin candy names
	// its source; whether the plugin runs compiled-in (in-proc) or out-of-process is
	// the SEPARATE charly.yml `compiled_plugins:` selection, never a manifest
	// sentinel. (The former `source: builtin` form was retired — it duplicated the
	// compiled_plugins selection and had a dead in-repo-module fallback.)
	source!: #PluginSource @go(Source,type=string)
	// release: the plugin RELEASE this declaration pins (D-CORE-4's "an embedded plugin
	// runs only when a project declares that exact module, release and digest"). It is the
	// release identity a resolver reports and compares — a charly CalVer-style tag for a
	// first-party plugin release, else the publisher's own version string. Optional: a
	// bare local candy pins nothing, and an unpinned declaration is a legitimate
	// development state — what is NOT legitimate is a pin that only PRETENDS to pin.
	release?: string & !="" @go(Release)
	// digest: the artifact's INDEX digest — the only PLATFORM-INDEPENDENT digest in a
	// multi-platform artifact. MEASURED: a plugin artifact carries one manifest per
	// platform, so four per-platform manifest digests; an unqualified `digest:` would be
	// ambiguous, while the index digest identifies the whole release. The consumer derives
	// the selected platform's manifest digest by selection, from this.
	//
	// PRECEDENCE, when a plugin is both declared here and addressed by an `#OciRef` that
	// carries its own `@sha256:` — the two must AGREE, and a disagreement is a hard load
	// error (one pin, two spellings, never two competing answers). The ref's digest is what
	// the transport FETCHES; this one is what the served bytes must BE.
	//
	// Declared and compared, never derived: the same source rebuilt elsewhere produces a
	// different binary, so a digest can only be checked against what was published.
	digest?: string & =~"^sha256:[a-f0-9]{64}$" @go(Digest)
	// requires: the OTHER plugins this plugin depends on. Declared as (class, word)
	// capabilities; the host resolves each against the provider registry and
	// connects it declaratively (the same lazy-connect chain a call-time
	// ExtraRef drives), so a plugin's internal peer need no longer depends on the
	// peer being referenced by the project's own plans. `source` names the peer's
	// candy ref for a peer outside the project closure; `optional: true` makes an
	// absent peer a skip rather than a load failure. Applied identically in every
	// placement (compiled-in, project-declared external, demand-loaded).
	requires?: [...#PluginRequirement] @go(Requires)
	// primary: verb word → the input field its scalar sugar shorthand targets
	// (`file: /x` → plugin_input: {<primary>: "/x"}). Declared in the MANIFEST so
	// the byte-gated prescan registers it BEFORE the out-of-process provider
	// connects (the parse-time desugar needs it pre-parse); the served
	// ProvidedCapability.Primary mirrors it for the compiled-in placement.
	primary?: {[string]: string & !=""}
})

// #GithubRef — the canonical github module/candy SOURCE shape
// (github.com/org/repo[/sub-path]), shared by every field that names a remote
// plugin/candy module (the plugin `source:`, a requirement's `source:`) so the
// pattern is defined once (R3). Each referencing field pins its Go type to string
// (`@go(...,type=string)`), so `spec.PluginSource`/`Plugin.Source` stay plain strings.
#GithubRef: string & =~"^github\\.com/[^/]+/[^/]+(/.+)?$"

// #OciRef — the registry-hosted SOURCE shape: the git-free sibling of #GithubRef,
// `oci://<registry>[:<port>]/<repository>[:<tag>][@sha256:<digest>]`.
//
// A plugin release publishes its provider binary per platform as an OCI
// image-spec v1.1.1 artifact, so a consumer that has neither the plugin's source
// checkout nor a Go toolchain fetches the BINARY instead of building it — the
// direction DESIGN.md D-CORE-4/D-PLUG-4 and TODO item 6.8 set, where an embedded
// plugin runs only on an exact match and everything else is fetched prebuilt.
//
// A `@sha256:` digest, when present, is AUTHORITATIVE: it is what the consumer
// verifies the fetched bytes against, and it is what keys the content-addressed
// store (D-STORE-3/D-STORE-4). A tag without a digest resolves to a digest the
// consumer records and reports; it is never silently re-resolved on a later run.
#OciRef: string & =~"^oci://[a-z0-9.-]+(:[0-9]+)?/[a-z0-9._/-]+(:[A-Za-z0-9._-]+)?(@sha256:[a-f0-9]{64})?$"

// #PluginSource — where a plugin's provider comes from: a git MODULE (#GithubRef,
// the legacy default, fetched and host-built) or a registry ARTIFACT (#OciRef,
// fetched prebuilt for the consumer's platform). ONE def, used by BOTH the
// plugin's own `source:` and a requirement's `source:` (R2/R3), so a peer plugin
// is reachable by either route without a second declaration surface.
#PluginSource: #GithubRef | #OciRef

// #PluginRequirement — one declared inter-plugin dependency. CLOSED.
#PluginRequirement: close({
	// capability: the peer's "<class>:<word>" (e.g. "verb:enc").
	capability: #PluginCapability
	// source: the peer's candy ref, for a peer NOT in the project's candy closure —
	// fetched declaratively instead of by a call-time ExtraRef. Same two arms as the
	// plugin's own `source:` (#PluginSource): a git module or a registry artifact.
	source?: #PluginSource @go(Source,type=string)
	// optional: when true, an absent peer is recorded and skipped rather than
	// failing the load. Default false — a declared dependency must resolve.
	optional?: bool
})

// #PluginCapability — a capability IDENTITY string. class ∈ the closed ProviderClass
// set; word is lowercase-hyphenated. A class="command" capability MAY carry a THIRD,
// PARENT segment — "<class>:<word>:<parent>" (e.g. "command:generate:box" for
// `charly box generate`) — because a command is dispatched through the CLI grammar,
// where two plugins legitimately serve the SAME word under different parents
// (command:feature:box vs top-level command:feature). The parent is part of the
// capability's IDENTITY, so it is DECLARED here (authored) rather than inferred from
// plugin code: the host keys the provider registry and the generated word→ref index by
// the full identity, and an out-of-process plugin nests exactly like a compiled-in one.
// Every non-command class is two-segment.
//
// #ProviderClassNames — the CLOSED provider-class vocabulary (the classes a
// `plugin.providers:` capability may name). THE single source: schemagen emits
// spec.ProviderClasses from it (the Go closed set both charly's providerClasses and
// plugin-box's validPluginClasses derive from — parser consolidation F4.2).
//
// The CUE-side class PATTERN deliberately does NOT derive from this list any more
// (opencharly/charly#853, plugin-box#29): a pattern built from the list REJECTS an
// undeclared class as malformed, so the rule that is meant to NAME the class and this
// set could never be reached for any undeclared class. The pattern owns SYNTAX; the
// Go rule owns the VOCABULARY. This list stays the ONE source for the Go side, and it
// is kept in step with that rule by the tests that cover it - not by a regex.
#ProviderClassNames: ["kind", "deploy", "verb", "step", "build", "builder", "command", "engine", "workflow", "loader", "refs", "agent-runtime", "terminal", "type"] @go(-)

// #ProviderClassPattern — the class segment is STRUCTURAL: any well-formed
// lowercase-hyphenated class. It deliberately accepts a class #ProviderClassNames
// omits, so the Go rule can report it as an UNKNOWN PROVIDER CLASS naming the class
// and the set it was checked against (opencharly/charly#853, plugin-box#29).
#ProviderClassPattern: "^[a-z][a-z0-9-]*:[a-z0-9][a-z0-9_-]*$" @go(-)

// #CommandParentPattern — the THREE-segment form ONLY a class="command" capability
// may carry: "command:<word>:<parent>". Kept as its own computed regex so the
// command-only rule is enforced in the type itself (a `deploy:x:y` / `verb:x:y` is
// rejected), not in prose.
#CommandParentPattern: "^command:[a-z0-9][a-z0-9_-]*:[a-z0-9][a-z0-9_-]*$" @go(-)

// #PluginCapabilityPattern — the ONE capability-identity regex: a two-segment
// "<class>:<word>" for every class, OR the three-segment command-only
// "<command>:<word>:<parent>". Composed from the two computed patterns (never a
// hand-written alternation) and consumed by #PluginCapability.
#PluginCapabilityPattern: #ProviderClassPattern + "|" + #CommandParentPattern @go(-)

// #PluginCapability — a capability identity: "<class>:<word>", or the command-only
// three-segment form "<class>:<word>:<parent>". The class must be WELL-FORMED here and
// DECLARED in #ProviderClassNames per the Go rule (charly's providerClasses /
// plugin-box's validPluginClasses), which is the side that NAMES an undeclared class;
// word and parent are lowercase-hyphenated.
#PluginCapability: string & =~#PluginCapabilityPattern

// --- vocabulary tables (S3) --------------------------------------------------
// Every closed set of words is a table keyed by word, `<x>Word` is derived from it,
// and the enum an author meets is `or(<x>Word)` — so the table and the enum cannot
// disagree and a new word is ONE row here. `@vocab` names the owner (§3.1): these
// sets are compiled into THIS contract module, so the owner is `spec`.
//
// Each table is named after its word when that name is unique in the schema, and
// `<definition><Field>` when it is not; the comment above it names its site.

// #Candy.status
_candyStatus: {testing: {}, working: {}, broken: {}} @vocab(spec)
_candyStatusWord: [for w, _ in _candyStatus {w}]
// #PackagingSystemdUnit.scope
_packagingSystemdUnitScope: {system: {}, user: {}} @vocab(spec)
_packagingSystemdUnitScopeWord: [for w, _ in _packagingSystemdUnitScope {w}]
// #PackagingSystemdUnit.restart
_packagingSystemdUnitRestart: {
	no: {}
	"on-failure": {}
	always: {}
	"unless-stopped": {}
} @vocab(spec)
_packagingSystemdUnitRestartWord: [for w, _ in _packagingSystemdUnitRestart {w}]
// #CandyService.restart
_candyServiceRestart: {no: {}, "on-failure": {}, always: {}, "unless-stopped": {}} @vocab(spec)
_candyServiceRestartWord: [for w, _ in _candyServiceRestart {w}]
// #CandyService.scope
_candyServiceScope: {system: {}, user: {}} @vocab(spec)
_candyServiceScopeWord: [for w, _ in _candyServiceScope {w}]
// #CandyService.kind
_candyServiceKind: {program: {}, eventlistener: {}} @vocab(spec)
_candyServiceKindWord: [for w, _ in _candyServiceKind {w}]
// #CandyService.type
_candyServiceType: {
	simple: {}
	exec: {}
	forking: {}
	oneshot: {}
	notify: {}
	idle: {}
} @vocab(spec)
_candyServiceTypeWord: [for w, _ in _candyServiceType {w}]

// -----------------------------------------------------------------------------
// #Resolved* — the RESOLVED twins of the authored candy sub-shapes.
//
// THE AUTHORED/WIRE SPLIT, per DESIGN.md 3.1 and 10.2 and the precedent that landed
// the `vm` unit (spec#328's KindGate{Def, WireDef}; spec's charly_names.go:
// "VmSpec is the charly name for the vm entity: the authored #Vm moved into
// plugin-substrate; VmSpec = ResolvedVm").
//
// The authored defs above (#CandyAlias, #CandyVolume, ...) are the shapes a user
// WRITES under `candy:`; 3.1 assigns them to the plugin that owns the candy body.
// The resolved twins below are what a consumer DECODES an opaque body into; 10.2
// assigns them to spec and they are generated into Go exactly like every other spec
// shape.
//
// They are written out EXPLICITLY rather than embedding the authored def, for the
// reason #ResolvedVm states: the resolved envelope carries PLAIN post-default
// values, not the authored def's validation machinery (a volume name's regex, an
// alias command's non-emptiness). That is also why the twins cannot drift from the
// authored defs -- they answer different questions, which is what makes 3.1 and
// 10.2 satisfiable at once without a copy of any authored shape.
// -----------------------------------------------------------------------------

// #ResolvedCandyAlias — one entry of a candy's `alias:` list, post-default.
#ResolvedCandyAlias: {
	name:    string @go(Name)
	command: string @go(Command)
}

// #ResolvedCandyVolume — one entry of a candy's `volume:` list, post-default.
// `sharing` empty means exclusive for data written before the field existed.
#ResolvedCandyVolume: {
	name: string @go(Name)
	path: string @go(Path)
	sharing?: string @go(Sharing)
}
