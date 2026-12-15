package schema

// CUE schema for the UNIFIED `#Node` model — ONE name-first node shape for ALL of
// charly.yml: `<name>: {<kind>: <FULL BODY>, <member-name>: <entity>…}`.
//
// THE COMPACT GRAMMAR. An entity is a mapping with EXACTLY ONE kind-word key whose
// value is the COMPLETE per-kind body — scalars, collections, and the ordered
// `step:` list all INLINE (the schema-compaction cutover deleted the former
// named data/step child-node layer). The only other children an entity may carry
// are sub-ENTITY members, and only under a deployable (#ResourceKind) kind — the
// member NAME is load-bearing (tree-position venue + `${HOST:member}` addressing).
// A step is one intent key (run/check/harness_check/harness_run). A check step
// carries its verb as its one other key, `<word>: <input>` (schema/step.cue).
//
// STRICTNESS: the kind value decodes through the COMPLETE closed per-kind def
// (#Candy/#Deploy/…), so unknown-field typo detection comes from the def itself;
// the loader (node_parse.go) hard-errors a typo'd/absent/double discriminator, a
// member under a non-deployable kind, and a member named like a kind word.

// EVERY authoring kind is now EXTERNALIZED to a plugin — there are NO #Node arms left
// (C2-candy externalized the LAST one, `candy`, to candy/plugin-candy, after C2-group +
// C2-substrate). Each kind is recognized dynamically by the loader via a registered ClassKind
// provider (classifyDisc → providerRegistry.ResolveKind → recognizedKind), and its VALUE is
// validated HOST-SIDE against the KEPT core value defs (#CandyValue / #VmValue / …
// below) in runPluginKind (foldCandyKind / foldSubstrateKind) — a self-contained plugin schema
// cannot carry these rich core-referencing values (#Candy/#Box/#Deploy/#Vm/#LibvirtDomain/…).
// A kind whose body HAS moved to its plugin (`pod`, then the kinds still to come) is gated by
// the def that plugin's capability DECLARES (`InputDef`), resolved from the composed unit.
// The substrate kinds keep their
// #ResourceKind membership (so the loader still nests their members); candy is decoded by the
// BOOTSTRAP-CRITICAL core candyIsImage + buildCandy (which the discovered-candy pre-check calls
// directly — they stay core, so the COMPILED-IN plugin-candy has no bootstrap cycle). So #Node
// is now an OPEN struct (any node-shaped mapping) — the structural gate only; per-kind value
// closedness is the host-side gate. `_reservedNode` (the former child-name-shadow guard) is gone
// with the last arm — no core kind keyword remains for a child name to shadow.

// #ResourceKind — the DEPLOYABLE kinds: the kinds that nest a sub-ENTITY (resource)
// child (a deploy-into / alongside member), so a `<name>: {<kind>:…, <child>:
// {<resource-kind>:…}}` node is a deploy-shaped node. Every OTHER kind admits only
// data + step children. The loader (node_parse.go) classifies a resource child against
// this set; schemagen emits it as spec.ResourceKinds so the Go side derives the
// deployable vocabulary from this ONE CUE source instead of a hand list. (node.cue's
// per-arm child gate stays structural `_` — the deployable-vs-not check is the layered
// loader check; this enum is its single vocabulary source.)
//
// NOTE: NONE of these has a #Node arm anymore — the substrate kinds
// (C2-substrate) and candy (C2-candy) are ALL plugin-served, so the arm-derived KindWords is
// now EMPTY (group's arm left at C2-group; the group KIND itself is now removed from this set). #ResourceKind is INDEPENDENT of KindWords: it is the set of kinds that NEST members
// (so the loader classifies a resource child + nests it), NOT the set with a #Node arm. Their
// members are pre-decoded host-side (sdk/loaderkit.BuildResourceMemberChildren, reached through
// the ProjectLoader seam) and threaded to the plugin via
// op.Env (F5); the parser gate admits them because resourceKindSet has them. candy is NOT a
// resource kind (it nests no deploy members — it is the box⊻layer factory).
#ResourceKind: or(_resourceKindWord) @go(-)

// ---------------------------------------------------------------------------
// Per-kind node VALUES — the COMPLETE per-kind def, authored INLINE: the kind
// value IS the full body (scalars + collections + `step:`), validated directly
// against the closed def. CUE owns closed-typo / unknown-field strictness.
// ---------------------------------------------------------------------------
// EDGE-INHERIT cutover D: `box:` merges INTO `candy:`. A `candy:` node is EITHER a
// LAYER fragment (#Candy, no base/from) OR a full IMAGE (#Image — a #Box that REQUIRES
// `base:` or `from:`, the former box:), routed by that marker in the loader
// (candyIsImage → uf.Box vs uf.Candy). The image arm REQUIRES base⊻from, and
// #Candy is the DEFAULT (`*`): an IMAGE carries base/from → bottoms #Candy (closed, no
// base) → resolves to #Image; a LAYER carries neither → #Image is incomplete (its base/
// from required-but-absent) while #Candy matches → the default resolves it to #Candy.
// That keeps the disjunction CONCRETELY validatable (a raw `#Candy | #Box` is NOT: a
// required-but-absent field is INCOMPLETE, not bottom, so a layer never eliminates the
// image arm). @go(-): the Go types are spec.Candy + spec.Box (decode picks by shape).
//
// C2-candy: candy has NO #Node arm anymore (externalized to candy/plugin-candy). #CandyValue is
// KEPT as the HOST-SIDE value gate: runPluginKind → foldCandyKind validates a candy node's value
// against #CandyValue (validateKindValueCUE) — the SAME closedness the #CandyArm gave — then runs
// candyIsImage + buildCandy (core, unchanged) and folds plugin-candy's echo into uf.Box/uf.Candy.
#Image:      #Box & ({base: string & !=""} | {from: string & !=""})
#CandyValue: (*#Candy | #Image) @go(-)

// #KindValueDefs — the value-gated kinds: each kind word whose authored VALUE the host
// closedness-gates (validateKindValueCUE), mapped to the def that gates it. schemagen extracts it
// into spec.KindValueDefs (the #PipelineClassRoutes precedent — a @go(-) def extracted into a Go
// table) and refuses a row naming a def that does not exist. It is written out rather than derived
// from the `#<X>Value` def NAME because the suffix is not reserved for kinds: DESIGN.cue's host
// protocol names #StoreValue (the `get` output, §4.6), which a name-only derivation registered as a
// kind called "store" (the #WorkflowValue incident's class).
#KindValueDefs: {candy: "#CandyValue"} @go(-)
// EVERY authoring kind is externalized to a plugin unit — the build-vocabulary kinds
// (`distro:`/`builder:`/`init:`/`resource:`), the AI-CLI grader `agent:`, the sidecar
// `sidecar:`, the substrate kinds
// `pod:`/`vm:`/`kubernetes:`/`local:`/`kindcluster:`/`kubevirt:` (C2-substrate), AND the box⊻layer
// factory `candy:` (C2-candy) — so NONE has a #Node arm; such a node passes #NodeDoc as a
// registered non-core discriminator (the OPEN #Node struct). The former targetless deploy kind
// `group:` (C2-group) is REMOVED (the member-tree cutover — the dual representation is forbidden
// at R10): the FIRST member becomes the deploy's primary substrate node, the group scalars move
// onto that primary, remaining members stay deploy-level siblings — the `charly migrate` rewrite
// (the charly wave) converts authored configs. A plugin with a self-contained served
// #*Input schema (distro/builder/…) is validated by that schema (runPluginKind →
// validateAuthoredPluginInput); candy, whose value is rich + core-referencing
// (#Vm/#Deploy/#LibvirtDomain/#Candy/#Box/…) and so cannot be a self-contained plugin schema, is
// validated HOST-SIDE against the KEPT #CandyValue def above (runPluginKind →
// validateKindValueCUE). The core #Distro / #Builder / #Init / #Resource / #Agent /
// #Sidecar / #Vm / #Deploy / #Candy / #Box defs
// (schema/*.cue) are KEPT — they still generate spec.Distro / spec.Vm / spec.Candy / spec.Box /
// … (the canonical types the plugins' Invoke and the host decode into); `#Pod` and `#Local` are
// the five that have moved (`pod`, `local`, `kubernetes`, `kindcluster`, `kubevirt` — to plugin-substrate's
// CUE module), and only `#Pod`'s shared `#PodSidecar` stays here
// because the contract's own `#ResolvedPod` cites it. For the substrates
// candy/plugin-substrate ECHOES the host-pre-decoded canonical node (deploy DeployNode or
// per-substrate template), and candy/plugin-candy ECHOES the host-pre-decoded box⊻layer node
// (candyIsImage + buildCandy → spec.Box / spec.Candy) — the host folds into uf.Deploy /
// uf.Pod / uf.VM / … (substrate) and uf.Box / uf.Candy (candy).

// #DeployValue — the AUTHORED deploy shape (the disjunct under each substrate arm):
// the COMPLETE #Deploy minus the structural nested/peer maps + the derived target —
// all loader-derived from tree position, so authoring any of them is a closed-schema
// rejection (`run: charly migrate`). The substrate kind at the EDGE supplies the
// target; from:/image: supply the cross-ref (EDGE-INHERIT cutover B; was #DeployValue).
#DeployValue: #Deploy & {nested?: _|_, peer?: _|_, target?: _|_, member_of?: _|_, inside?: _|_, descent?: _|_}

// ---------------------------------------------------------------------------
// The unified node — an OPEN struct. C2-candy externalized the LAST #Node arm (`candy`,
// to candy/plugin-candy), after C2-group + C2-substrate. There are NO per-kind arms left:
// EVERY kind is plugin-provided (recognized via a registered ClassKind provider) and its
// VALUE is validated HOST-SIDE against the KEPT #CandyValue / #<Kind>Value defs above
// (runPluginKind → foldCandyKind / foldSubstrateKind → validateKindValueCUE). So #Node is
// the STRUCTURAL gate only: a node must be a mapping (a scalar entity value is rejected). The
// discriminator + per-child strictness is the LAYERED loader check (node_parse.go classifies
// each child + HARD-ERRORS a typo'd/absent/double discriminator and a wrong-kind child); the
// step-CHILD Op fields are typed by the VALIDATE entrypoint (charly box validate →
// loaderkit.ValidateNodeFormSteps). nodeDiscriminators (schemagen) derives an EMPTY
// KindWords from this arm-less #Node — every kind resolves via its ClassKind provider.
#Node: {...}

// #NodeDoc — a whole charly.yml document in unified node-form: the reserved DOCUMENT
// directives plus a flat map of name-first entity nodes. Validating a document
// against #NodeDoc is the load-time "validate-before-execute" gate.
#NodeDoc: {
	repo?:     string & !=""
	plugin?:   #PluginSet // D-PLUG-4
	import?:   _
	discover?: _
	// default — the document's step of the defaults chain (DESIGN §14.5, D-DEF-2): the node form
	// plus the registry its boxes are published to (#DocumentDefault, D-CANDY-10). A box's own
	// fields are never defaulted; a repository shares them through a composed base box or candy.
	default?: #DocumentDefault
	// `defaults` is the retired repository-wide block (D-DEF-1: no `defaults` block exists): it is
	// excluded from the node-name pattern below and declared nowhere, so the closed document rejects
	// it with `field not allowed` and `charly migrate` moves its fields to their homes.
	// section — each plugin's own section of the LOCAL document (D-STORE-2), by plugin name. The
	// plugin that owns a section validates it against its own schema.
	section?: {[#Name]: #Opaque} // S10: each plugin's own section, under its own schema
	provides?: _
	// cache — the per-host LOCAL cache status (git metadata cache: latest tags,
	// default branches, resolved refs, downloads). Lives in the per-host charly.yml
	// ($XDG_CONFIG_HOME/charly/charly.yml) — the single home for local system state — NOT
	// in ad-hoc JSON files under $XDG_CACHE_HOME/charly/repos. Recognized here so a
	// document carrying it is not mis-read as a node named "cache". Shape:
	// schema/cache.cue #CacheConfig.
	cache?: _
	// ledger — the per-host INSTALL LEDGER (deploy/candy/step records). The
	// unified home for what is installed on this host, replacing the per-deploy
	// JSON files under ~/.config/charly/installed/deploys/. Recognized here so
	// a document carrying it is not mis-read as a node named "ledger". Shape:
	// schema/ledger.cue #LedgerConfig.
	ledger?: _
	// system — the per-host LOCAL SYSTEM INFO (hostname, distro, kernel, arch,
	// GPU, …). Recognized here so a document carrying it is not mis-read as a node
	// named "system". Shape: schema/system.cue #SystemInfo.
	system?: _
	// clean — the per-host RETENTION knobs (schema/clean.cue #CleanSection), the
	// machine-scoped ceiling D-STORE-7's sweep keeps a named store within.
	// Recognized here so a document carrying it is not mis-read as a node named
	// "clean" — and TYPED, unlike its `_` siblings above, because the requirement is
	// that an UNDECLARED key inside this new section is a load error: `_` would
	// accept a typo and the retention plugin would silently fall back to its default.
	clean?: #CleanSection
	// providers — the registry membership manifest (provider class → the words it
	// contributes). Read at init by registry_bootstrap.go to drive built-in provider
	// registration from the embedded charly.yml (the binary's default config);
	// recognized here so a document carrying it is not mis-read as a node named
	// "providers". A gate keeps it in bijection with the compiled-in instances.
	providers?: {[string]: [...string]}
	// compiled_plugins — the plugin CANDIES compiled into the charly binary (in-proc
	// placement). Read by the pluginsgen generator to emit charly/plugins_generated.go
	// (registerCompiledPlugin per entry) + the repo-root go.work; recognized here so a
	// document carrying it is not mis-read as a node named "compiled_plugins". A plugin
	// candy not listed still loads OUT-OF-PROCESS when referenced (the coexist path).
	compiled_plugins?: [...string]
	// context_ignore_baseline — the built-in build-context ignore patterns (VCS/binary
	// excludes + cache-hygiene globs), formerly the Go var baselineContextIgnore, now
	// data in the embedded charly.yml. Read by generate.go to emit .containerignore /
	// .dockerignore; the local document's section.build.context_ignore overlays on top.
	context_ignore_baseline?: [...string]
	// ovmf_paths — distro family (fedora|arch|debian) → secure/nonsecure ordered OVMF
	// firmware candidate path pairs, formerly inline literals in ovmf_paths.go. The
	// alias→family resolution + secure selection + unknown-distro union stay Go logic;
	// only the path DATA is here. {code, vars} per candidate.
	ovmf_paths?: {[string]: {secure: [...{code: string, vars: string}], nonsecure: [...{code: string, vars: string}]}}
	// ovmf_distro_aliases — host distro ID → OVMF firmware family (fedora|arch|debian),
	// formerly the inline switches in ovmfCandidatesForDistro + ovmfNotFoundError
	// (ovmf_paths.go); an unlisted distro tries the union of all families (logic).
	ovmf_distro_aliases?: {[string]: string}
	// install_hints / device_descriptions / device_patterns / gpu_vendors / pci_class_labels /
	// distro_package_managers / distro_family_map are GONE (K5 seam-death): they were core's
	// embedded-charly.yml data feeding the former "hostprobe" HostBuild kind, used by no other
	// charly.yml (project or box) ever. candy/plugin-gpu and candy/plugin-doctor now carry
	// their own independent copies as plain (non-#NodeDoc) embedded YAML — see
	// candy/plugin-gpu/data.yml and candy/plugin-doctor/data.yml.
	{[!~"^(repo|import|discover|default|defaults|section|provides|cache|ledger|system|providers|compiled_plugins|context_ignore_baseline|ovmf_paths|ovmf_distro_aliases)$"]: #Node}
}

// --- vocabulary tables (S3) --------------------------------------------------
// Every closed set of words is a table keyed by word, `<x>Word` is derived from it,
// and the enum an author meets is `or(<x>Word)` — so the table and the enum cannot
// disagree and a new word is ONE row here. `@vocab` names the owner (§3.1): these
// sets are compiled into THIS contract module, so the owner is `spec`.
//
// Each table is named after its word when that name is unique in the schema, and
// `<definition><Field>` when it is not; the comment above it names its site.

// #ResourceKind
_resourceKind: {
	pod: {}
	vm: {}
	kubernetes: {}
	local: {}
	kindcluster: {}
	kubevirt: {}
} @vocab(spec)
_resourceKindWord: [for w, _ in _resourceKind {w}]

// The canonical D-DOC-1 envelope shares the runtime node vocabulary. Source
// authority is checked before merging or applying keeper values (D-DOC-2).
#Document: {
	repo?:     #Repo
	plugin?:   #PluginSet // D-PLUG-4
	import?:   {[#Namespace]: #ImportRef}
	discover?: #TextSet
	default?:  #DocumentDefault // the document's step of the defaults chain (§14.5)
	driver?:          #Driver
	resource?:        {[#Name]: #Resource} // the host resources a lease may take (D-HW-4)
	local_install?:   bool                         // the switch of D-STORE-9
	section?:         {[#Name]: #Opaque}          // S10: each plugin's own section, under its own schema
	port_range:       *_defaultPortRange | #PortRange // where derived and `auto` ports are leased from; the schema default is the last step of D-DEF-3 (§17.1, D-PUB-3)
	[#TopName]: #Node
} @owner(core) @go(-)

// D-REF-3: a released repository pinned by release and digest, or a local path. An `import:`
// value and a pin write the manifest string (`@github.com/<owner>/<name>:<tag>`), parsed by core
// into {repo, release, digest} with the tag resolved to its verified tree digest (D-VAL-24).
#AuthoredRepositoryRef: =~"^@github\\.com/[A-Za-z0-9-]+/[A-Za-z0-9_.-]+:[A-Za-z0-9._/-]+$" @owner(core)
#PinFields: {release!: #Release, digest!: #Digest} @owner(core)
// D-REF-3: an `import:` value is authored as the manifest string for a GitHub repository, as the
// map for a repository on any other host (whose `host/owner/name` form the string cannot carry),
// or as a path — one authored surface per import.
#ForeignRepo: =~"^[a-z0-9-]+\\.[a-z0-9.-]+/[A-Za-z0-9-]+/[A-Za-z0-9_.-]+$" & !~"^github\\.com/" @owner(core)
#ForeignImportRef: {repo!: #ForeignRepo, #PinFields...} @owner(core)
#LocalImportRef: {path!: #Text} @owner(core)
#ImportRefAlt: {
	manifest: #AuthoredRepositoryRef
	foreign:  #ForeignImportRef
	local:    #LocalImportRef
} @owner(core)
#ImportRef: or([for _, a in #ImportRefAlt {a}])

_defaultPortRange: #PortRange & {from: 40000, to: 49999} @owner(core) // port_range where the local document sets none (§17.1)
