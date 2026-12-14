package schema

// CUE schema for the `deploy` AND `check` kinds. Both validate ONE
// DeployNode (charly/deploy.go): a `deploy:` map entry, or a `kind: check`
// bed (disposable:true + usually iterate:/plan:). #Deploy is the base node;
// #Check narrows it to the bed invariants. CLOSED. Shared defs REFERENCED, not
// redefined (R3): #Step/#Op/#Security/#InstallOpts/#Duration/
// #EntityRef/#Publication/#VmSize/#Sidecar/#ShellSpec live in 00_common.cue / sidecar.cue.

// #DeployTraits is a SUBSTRATE kind's DECLARED deploy behaviour (P9): a substrate plugin
// advertises it per word over Describe (ProvidedCapability.deploy_traits), and kit.StampDescent
// stamps it onto every node's #DescentDescriptor. It is the SINGLE plugin-declared source for
// "how does this substrate behave in the deploy chain", so the kernel consults the traits off
// node.Descent BY TRAIT — never by switching on the substrate kind word (the boundary law).
// Canonical table: pod=container+image_backed+image_context+selectors[engine];
// vm=ssh+machine_venue+exclusive_venue+selectors[backend]; local=shell+machine_venue;
// kubernetes=shell+image_context+leaf_only; zero value =
// external-in-place. Not authored — charly-written state stamped at load.
#DeployTraits: {
	// venue: how commands physically execute in this substrate's venue:
	//   container — podman/docker exec into the container by name (pod).
	//   ssh       — an ssh hop into the host machine guest (vm).
	//   shell     — the substrate's own root executor runs on the host (local; kubernetes host-side).
	//   parent    — reached via the parent's venue, no own executor.
	//   kubevirt  — an ssh hop into a guest whose machine is a CLUSTER-managed CR (a KubeVirt
	//               VirtualMachine), whose lifecycle an out-of-process plugin owns (NOT `charly vm`);
	//               distinct from `ssh` so a venue test names the host-libvirt vm unambiguously.
	//   none      — external-in-place (zero value).
	venue?: or(_venueWord) @go(Venue, type=string)
	// image_backed: the substrate runs a baked OCI image (pod).
	image_backed?: bool @go(ImageBacked)
	// image_context: the substrate composes over an image build context (pod overlay, kubernetes manifests).
	image_context?: bool @go(ImageContext)
	// machine_venue: the substrate is a full machine with a system init (host/vm/local) — its
	// services render as systemd units, not a container init.
	machine_venue?: bool @go(MachineVenue)
	// exclusive_venue: the substrate holds an exclusive host-resource lease boundary (vm).
	exclusive_venue?: bool @go(ExclusiveVenue)
	// leaf_only: the substrate is a deploy-chain LEAF — it cannot be descended into (kubernetes).
	leaf_only?: bool @go(LeafOnly)
	// bracketed_lifecycle: the substrate's Start/Stop accept direct-mode CLI opts (env/port/
	// volume/bind/no-auto-detect on Start, unmount on Stop) AND need the Q1 resource-arbiter
	// claim bracketed around the dispatch (pod). A substrate that manages its own venue
	// lifecycle + resource claim (vm, via `charly vm start`/`stop`) leaves this false.
	bracketed_lifecycle?: bool @go(BracketedLifecycle)
	// bed_target: the substrate is a valid `kind:check` bed target — pod/vm/local run a
	// disposable check bed; kubernetes (leaf_only) does not. validateCheckBeds reads this instead of
	// switching on the substrate word (the boundary-law incomplete-seam gate).
	bed_target?: bool @go(BedTarget)
	// supports_ephemeral: the substrate's Add/Del path wires the ephemeral register/teardown seam
	// (TTL timer + charly.yml persistence) — vm only today; pod/kubernetes reject `ephemeral: true` until
	// their Add/Del wire the same seam. validateEphemeral reads this instead of a substrate switch.
	supports_ephemeral?: bool @go(SupportsEphemeral)
	// supports_from_snapshot: the substrate has a backing chain `from_snapshot:` restores from — vm
	// only (pod/kubernetes have no backing chains). validateEphemeral reads this instead of a word switch.
	supports_from_snapshot?: bool @go(SupportsFromSnapshot)
	// host: the D-NEST-7 host row this kind adds to a PARENT it is nested in, as DATA: a nested
	// vm adds device kvm+vhost_net; a nested pod/kubernetes adds device fuse+tun and isolation
	// userns; local/agent/volume declare none. DESIGN.cue's `_deploymentKind` rows carry this
	// (`_#EngineHost`/`_#HypervisorHost`); the runtime consults the STAMPED trait, never the
	// substrate kind word (D-LAW-8, D-GEN-5).
	host?: #Need @go(Host,optional=nillable)
	// selectors: the authored DEPLOY SELECTOR fields this substrate accepts.
	//   "engine"  — a container-engine selector (pod).
	//   "backend" — a VM-backend selector (vm).
	//   "rootful" — a rootful-launch selector (pod; the engine must support it).
	// A loader reads this (together with the engine capability's `substrates`)
	// instead of switching on the substrate kind word: `engine:` on a substrate
	// without "engine" is an error, and likewise `backend:`/`rootful:`. This is
	// the DATA half of "engine: only on a pod deploy, backend: only on a vm deploy".
	selectors?: [...or(_selectorsWord)] @go(Selectors)
}

// #DescentDescriptor is the loader-DERIVED venue-hop descriptor (Cutover H + P9).
// candy/plugin-substrate declares its per-word #DeployTraits over Describe, and kit.StampDescent
// stamps them here so the deploy chain descends generically by TRANSPORT and every consult site
// reads the substrate behaviour off the stamped TRAITS — never by switching on the substrate
// kind word. transport/host_rooted are the DERIVED nesting view (from the traits); the closed
// transport set is the kernel's nesting-boundary vocabulary.
#DescentDescriptor: {
	// transport: how the deploy chain descends INTO this node's substrate (DERIVED from the
	// declared venue + leaf_only by kit.DescentFromTraits):
	//   none           — shares the parent venue; no hop (local).
	//   container-exec — enter the container by name (pod; podman/docker per engine).
	//   ssh            — an ssh hop into the guest (vm; kubevirt shares this transport).
	//   reject         — unreachable via the deploy chain (kubernetes → use kubectl).
	transport: or(_descentDescriptorTransportWord)
	// host_rooted: the substrate's own ROOT executor runs directly on the host
	// (local), so the check runner uses rootExecutorForDeployNode, not a container chain.
	host_rooted?: bool @go(HostRooted)
	// the plugin-DECLARED substrate traits (P9), stamped in by kit.StampDescent — the consult
	// sites read these instead of switching on the substrate kind word.
	#DeployTraits
}

#Deploy: {
	description?: string & !=""

	// target is DERIVED from the node's discriminator kind + cross-ref at load
	// (buildDeployNode/inferDeployTarget) — NOT authored in node-form. Optional
	// here so #Check's arms can pin it; the #DeployValue arm (node.cue) rejects an
	// authored `target:` outright. The former default `*"pod"` is dropped (Go's
	// classifyTarget supplies the empty→pod default). Generated as a plain Go
	// `string` (the loader stamps it; the CUE enum still validates a pinned value).
	target?: or(_targetWord) @go(Target,type=string) // loader-DERIVED (yaml:"-")

	// member_of is a loader-DERIVED runtime field (never authored; rejected by
	// #DeployValue): it marks a folded deploy-level member entry registered as a
	// top-level addressable Deploy entry at load. Generated for the Go tree-walker,
	// forbidden in authoring.
	member_of?: string @go(MemberOf)

	// agent_provisioned marks a resource member/child the AI deploys at run time
	// (the iterate-benchmark contract): image-less (no box:), not folded to a
	// top-level entry, exempt from the box-required validators. See deploy.go.
	agent_provisioned?: bool @go(AgentProvisioned)

	// descent is the loader-DERIVED venue-hop descriptor (the descent de-type,
	// Cutover H): the substrate plugin stamps it at OpLoad (via kit.StampDescent) so
	// the deploy chain (AppendHopForFlatPath) descends generically BY TRANSPORT,
	// never by switching on the substrate kind word. charly-written state, never
	// authored (rejected by #DeployValue).
	descent?: #DescentDescriptor @go(Descent,optional=nillable)

	// EDGE-INHERIT cutover B: the substrate kind is the EDGE discriminator (pod:/vm:/
	// kubernetes:/local: — the former targetless group: kind is REMOVED, the member-tree
	// cutover), so the deploy carries only NON-kind cross-refs:
	//   from  — inherit a SAME-kind template by name (vm/kubernetes/local deploys).
	//          A VM deploy may carry the unified NAME:TAG spelling `from: vm-name:snapshot`
	//          (tag = snapshot name): the loader splits the last `:` into from + from_snapshot,
	//          so `from: base:golden` == `from: base` + `from_snapshot: golden`. A VM entity
	//          name may not contain `:` — the split is unambiguous. Pod/kubernetes/image
	//          refs (ImageBacked) are NOT split (image tags legitimately contain `:`).
	//   A pod's `from:` names the box it runs, or the pod it is an instance of (D-DEP-9).
	//   image — the box a pod runs, resolved from its `from:`; a kubernetes deployment authors
	//          it, its `from:` being the cluster.
	// Per-substrate validity (image⊻from, source⊻from) is enforced in Go
	// (classifyTarget / validateDeploy), not CUE, so a `vm:` node is a VmSpec template
	// (source:) OR a deploy (from:) under ONE arm — the disjunction #Vm|#Deploy.
	from?: string & =~"^[a-z0-9]+([.-][a-z0-9]+)*(:[a-zA-Z0-9._-]+)?$" // the same-kind template ref, or the unified NAME:TAG spelling (VM deploys: the loader splits the last colon into from + from_snapshot); the entity part allows the NAMESPACE-QUALIFIED form (ns.entity, a git-linked import ref)
	image?: string & !=""

	kind?:     or(_deployKindWord)
	replica?:  int & >=0 @go(,type=int)
	restart?:  or(_deployRestartWord)
	schedule?: string & !=""

	tunnel?:     #Tunnel       @go(Tunnel,type=*TunnelYAML)
	dns?:        string & !="" @go(DNS)
	// provide: what this deployment provides beyond its box (D-CAP-3, DESIGN #DeploymentFields) —
	// a vm's endpoints among them, since a vm composes no candy chain to inherit them from. Its
	// `endpoint` entries are published by name like the box's (D-PUB-1).
	provide?: #Provide @go(Provide,optional=nillable)
	// publish: the host side of each provided endpoint this deployment publishes (D-PUB-1). Its
	// entry default covers the endpoints the composed stack provides (D-DEF-6).
	publish?: {[string]: #Publication} @go(Publish,type=map[string]Publication) @covers(provide=endpoint)
	// publication: the realized host side of each published endpoint (D-PUB-3) — one record per
	// deployment, whatever its kind (a vm's `ssh` among them). charly-written state, never
	// authored, and never written into a document (D-DOC-4).
	publication?: {[string]: #PublicationRecord} @go(Publication,type=map[string]PublicationRecord)
	// resolved_image: the concrete image ref the pod deploy's add_candy: overlay
	// build produced (`<deploy-key>-overlay:<hash>`), persisted by PrepareVenue so
	// config/start deploy EXACTLY that overlay (carrying the add_candy layers)
	// instead of re-resolving the base image: short-name by a CalVer sort that the
	// overlay alias can lose to the base on a same-minute build. charly-written
	// state, never authored; empty for a plain pod.
	resolved_image?: string & !="" @go(ResolvedImage)
	env?: {PATH?: _|_, [string]: #StrVal} @go(Env,type=map[string]string)
	env_file?: string & !="" @go(EnvFile)
	network?:  string & !=""
	engine?:   #EngineName
	// need is the capabilities the deployment (and its stack) must be granted (D-CAP-6, D-HW-1):
	// what a driver grants FROM — detection only answers whether the host can grant one (D-HW-1).
	need?: #Need @go(Need)
	// backend is the per-deploy VM-backend override (kind:vm only). It is valid
	// only on a substrate whose declared #DeployTraits.selectors includes
	// "backend"; the loader rejects it elsewhere from that data, never by a
	// substrate-name switch.
	backend?: #VmBackend @go(Backend)
	// namespace is the per-deploy containerd namespace override (kind:pod). The
	// default resolution stays in code: deploy > config > "default".
	namespace?: string @go(Namespace)
	// rootful is the per-deploy rootful-launch override (kind:pod). It is valid
	// only on a substrate whose declared #DeployTraits.selectors includes
	// "rootful"; the resolution stays in code: flag > deploy > env > config >
	// the engine capability's default.
	rootful?:  #RootfulMode @go(Rootful)
	security?: #Security    @go(Security,optional=nillable)
	secret?: [...#DeploySecret]
	// mount: the deployment's mount points by name (D-VOL-2) — a declared mount point, or any
	// name with its own `path`, mapped to a volume (a top-level `volume` node by `name`, or an
	// implicit inner node configured by `type`/`host`). Additive: the legacy `volume:` list below
	// is retired by the consumer cutover, not here.
	mount?: {[#Name]: #Mount} @go(Mount,type=map[string]Mount)
	volume?: [...#DeployVolume]
	// volume_project_checked marks that this deploy's PROJECT-declared `volume:` override has
	// already been consulted ONCE (true regardless of whether the project declared one), so
	// resolveDeployVolumes (candy/plugin-deploy-pod) never re-queries the project on a
	// subsequent `charly config`/`charly update` merely because the per-host overlay's Volume
	// field happens to be empty (that emptiness is ALSO produced by an unrelated overlay write —
	// e.g. the port-resolution block — that never touched volumes at all, so key-existence alone
	// cannot distinguish "checked, found nothing" from "not checked yet"). charly-written state
	// (like resolved_image), never authored.
	volume_project_checked?: bool @go(VolumeProjectChecked)
	// The Go type is OPAQUE (map[string]json.RawMessage): CUE still validates each
	// per-deploy sidecar override against #Sidecar, but the kernel stores it as
	// opaque bodies — ALL sidecar business logic lives in candy/plugin-sidecar's
	// OpResolve (the sidecar de-type, Cutover D). The host never reads Sidecar fields.
	sidecar?: {[string]: #Sidecar} @go(Sidecar,type=map[string]RawBody)
	forward_gpg_agent?: bool @go(ForwardGpgAgent,type=*bool)
	forward_ssh_agent?: bool @go(ForwardSSHAgent,type=*bool)

	plan?: [...#Step]
	iterate?: #Iterate @go(Iterate,optional=nillable)

	// add_candy: the extra candies this deploy composes on top of its image. It uses
	// the SAME ref vocabulary as every other candy ref site (#CandyRef): a bare name,
	// an @github… git ref, or an @oci://… registry ref. It carried no pattern at all
	// before, so a scheme typo (`@oci:/x`, `@s3://bucket/x`) was accepted here and
	// only failed later — as a nonsense git URL — with nothing pointing at this line.
	add_candy?: [...#CandyRef] @go(AddCandy)
	install_opts?: #InstallOpts @go(InstallOpts,optional=nillable)

	host?: string & !=""
	user?: string & !=""
	ssh_arg?: [...string] @go(SSHArgs)

	// Per-deploy VM-shape override, read by candy/plugin-vm's hostConfigResolve:
	// `from:` a kind:vm template and state a different size, instead of duplicating
	// the whole template for each consumer (R3). The spelling is `#Vm`'s own —
	// `cpu:` (singular) and `ram:` — so a template and every deploy that derives
	// from it read alike. Both were DEAD since the initial spec import (authorable,
	// zero readers/authors); the cpu one was misspelled `cpus:`, the lone VM-shape
	// outlier. The reader that gives them meaning already landed as
	// candy/plugin-vm#39 (chain-inheriting over `from:`); it reads these `cpu:`/
	// `ram:` spellings once plugin-vm bumps its spec pin to the tag THIS leg
	// produces. The wire shape lands here first.
	//
	// There is deliberately NO per-deploy `disk_size`: a kind:vm template's
	// disk_size builds the shared base disk ONCE and every deploy boots a read-only
	// COW overlay of it, so a per-deploy disk_size could not resize an already-built
	// disk. The dead field was removed rather than parked (R5) — a future
	// deliberate cutover may add a real per-deploy disk mechanism with a reader.
	cpu?: int & >=1 @go(Cpus,type=int)
	ram?: #VmSize

	deploy?: #KubernetesDeploy @go(Deploy,optional=nillable)

	resources?: #DeployResources @go(Resources,optional=nillable)
	expose?:    #DeployExpose    @go(Expose,optional=nillable)
	storage?: [...#DeployStorage]
	probes?: #DeployProbes @go(Probes,optional=nillable)

	from_snapshot?:    string & !=""  @go(FromSnapshot)
	cloud_init_clean?: bool           @go(CloudInitClean)
	vm_state?:         #VmDeployState @go(VmState,type=*VmDeployState)
	// kubevirt_state — the persisted runtime identity of a kind:kubevirt deploy
	// (the KubeVirt analog of vm_state): the cluster/context/namespace the domain
	// landed in, the boot-medium ref, and the managed port-forward local port.
	// Written by candy/plugin-kubevirt's lifecycle; the source of truth for
	// idempotent re-add + teardown. Validation-only (the Go type is hand-written,
	// mirroring VmState's own treatment).
	kubevirt_state?: #KubeVirtDeployState @go(KubeVirtState,type=*KubeVirtDeployState)
	// firecracker_state — the persisted runtime identity of a kind:firecracker deploy
	// (the microVM analog of vm_state/kubevirt_state): the host venue, the per-lease
	// microVM name, the host-side artefacts (API socket, vsock path, serial log, TAP),
	// the guest's address and the resolved artefacts — the source of truth for
	// idempotent re-add and teardown. Written by candy/plugin-firecracker's lifecycle.
	firecracker_state?: #FirecrackerDeployState @go(FirecrackerState,type=*FirecrackerDeployState)

	// snapshot — the check-bed snapshot-anchoring policy (§5.3.1): capture at
	// install finalize and reset before every check run, so a batch of PR runs
	// shares ONE golden disk (revert ≈ seconds vs fresh install ≈ 20-30 min).
	// VM-family only (vm + kubevirt; the substrate-word checks reject it on other
	// substrates).
	snapshot?: #VmSnapshotPolicy @go(Snapshot,optional=nillable)

	// update_gate — the check-bed's declarative R10 fresh-update change-class
	// switch: how the Step-5 acceptance gate re-verifies the bed (the declarative
	// twin of `charly check run --no-rebuild`). Check-bed only (like snapshot:);
	// meaningless on a plain deploy.
	//   full (default)         — the canonical destroy+recreate gate: `charly
	//                            update` rebuilds the venue from scratch (a VM
	//                            domain is destroyed + recreated, a pod image
	//                            rebuilt + container recreated) and re-checks it.
	//   restart-only           — replace the destroy/recreate with a plain venue
	//                            RESTART (a VM BOOTs its existing clone again, a
	//                            pod restarts its container) and re-runs
	//                            the check-live pass against the restarted
	//                            venue. The change class for runtime-PR-injection
	//                            software evals: a rebuild cannot alter a
	//                            runtime-injected artifact, so the full gate
	//                            spends its destroy/recreate time (~38s in the
	//                            measured omarchy PR-eval lane) proving nothing.
	//   skip                   — no update phase and no post-update pass (the
	//                            declarative twin of --no-rebuild). --no-rebuild
	//                            / --anchor still force skip structurally.
	// In-place (local/external) beds have no restartable venue: restart-only
	// leaves the gate step unchanged there (the in-place re-apply), same as full.
	update_gate?: *"full" | or(_updateGateWord) @go(UpdateGate)

	disposable?:  bool @go(,type=*bool)
	// keep_on_failure — whether a check bed that FAILS keeps its venue alive for
	// debugging. DEFAULT false: a failed (or timed-out) bed tears its venue down on
	// every exit path, so a stalled/failed lane never leaks a running VM/container
	// that spins CPU. Set true to retain the venue after a failure (the operator
	// then inspects it and destroys it explicitly). Distinct from the ephemeral
	// lifetime's own keep_on_failure (that one governs the TTL reaper's disposition
	// of an ephemeral deploy); this one governs the CHECK BED runner's failure tail.
	keep_on_failure?: bool @go(KeepOnFailure,type=bool)
	// parallel — the SUBSTRATE scalar covering the deploy's MEMBERS (Cutover C
	// task 3): when true, the check walk runs the deploy's whole-member plans as
	// INDEPENDENT Runner instances CONCURRENTLY (A4 — never share one Runner)
	// instead of the sequential member walk. Does NOT interact with `stage:` —
	// when a bed carries stages, stages dominate (stage groups execute in order;
	// within a stage, members run concurrently ALWAYS, by construction).
	parallel?:    bool @go(Parallel,type=bool)
	// instrument — run-scoped observation entries on this SUBSTRATE-NODE body
	// (the nested-capture instrument surface, Cutover A): each entry carries a
	// capture verb (ANY plugin word, authored as the `<word>: <input>` sugar),
	// a run-phase bracket, and an optional post-run pipeline. Owned by the bed
	// runner across run phases; evidence lands in
	// .check/<bed>/<calver>/evidence.yml. Valid on ANY deployable node body —
	// pod and vm venues alike; each entry validates against its venue kind
	// through the verb's OWN served context rules (the runner never branches on
	// capture kind).
	instrument?: [...#Instrument]
	lifecycle?:   or(_lifecycleWord)
	ephemeral?:   #Ephemeral   @go(Ephemeral,type=*EphemeralLifetime)
	preemptible?: #Preemptible @go(Preemptible,type=*PreemptibleConfig)
	requires_exclusive?: [...(string & !="")] @go(RequiresExclusive)
	requires_shared?: [...(string & !="")] @go(RequiresShared)

	// member is the ONE uniform ordered member tree per node (Cutover C task 0):
	// EVERY member child of this deploy — a deploy-level sibling of the kind key
	// AND an in-substrate entity key inside the kind body alike — hangs here
	// exactly once, in authored order. The former dual runtime tree maps
	// (Children = nested-inside venue; Members = brought-up alongside on the
	// shared network) DIED: alongside-vs-deploy-into is DERIVED from the entry's
	// position (see #Member), never stored as a tree branch. Loader-built (never
	// authored); the fold stamps the position from the authored depth alone.
	member?: [...#Member] @go(Member)
}

// #Member is ONE entry in a deploy node's uniform ordered member tree (Cutover C
// task 0) — the singular replacement of the dual Children/Members maps. The tree
// is uniform: ONE ordered member list per node, ONE entry shape, no per-class
// branches. position records WHERE the member hung in the authored document;
// alongside-vs-deploy-into is DERIVED from it at every consult site — never
// re-derived from the node's kind (the dead root-kind branch), never stored as a
// branch of the tree.
#Member: {
	// name is the member's tree key. Dot-free (validateDeploymentName): dots are
	// reserved for dotted-path CLI addressing (charly deploy add a.b.c).
	name: string & !=""
	// position is the member's authored POSITION (the fold stamps it from the
	// authored depth alone):
	//   deploy-level — a sibling of the kind key: a deploy-level MEMBER, brought
	//                  up alongside its parent on the shared network.
	//   in-substrate — an entity key inside the kind body: a NESTED member,
	//                  deployed into the parent's venue.
	position: or(_positionWord) @go(Position,type=string)
	// node is the member's own deploy node (the recursive tree edge).
	node: #Deploy
}

// #Check — a kind:check bed. Structurally IDENTICAL to #Deploy (same DeployNode
// Go struct), so it is a plain reference (R3 — no field duplication; stays CLOSED
// because #Deploy is closed). The bed-mode invariants the former `& (A|B|C)`
// disjunction expressed — disposable required + bed-legal target ∈ {pod,vm,local}
// for the deterministic/ephemeral modes, the iterate AI-benchmark mode,
// and the ephemeral⇒disposable promotion — are enforced in GO at load time
// (loaderkit.ValidateCheckBeds + the ephemeral validator beside it), which is the
// SINGLE source of truth for the actual deploy-form beds (a node-form check bed
// is a `deploy:` node validated via #DeployValue=#Deploy, so the disjunction was
// only ever applied to the legacy root-shape `check:` collection). Relaxing it to
// the alias removes that divergent parallel spec and lets gengotypes emit a real
// Check struct instead of an empty `struct{}`.
#Check: #Deploy

#Tunnel: (("tailscale" | "cloudflare") | {
		provider: or(_providerWord)
		tunnel?:  string & !=""
		public?:  #PortScope
		private?: #PortScope
}) @go(-) // gengotypes: hand TunnelYAML (spec/union_types.go)

// PortScope (tunnel.go): "all" scalar | a list of container ports | a
// port→hostname map (PortMap). Ports are ints; hostnames strings.
#PortScope: ("all" | [...int] | {[=~"^[0-9]+$"]: string}) @go(-) // gengotypes: hand PortScope

// DeployProbes (deploy.go) — each probe is an inline Op (the check verb vocab).
#DeployProbes: {
	liveness?:  #Op @go(Liveness,optional=nillable)
	readiness?: #Op @go(Readiness,optional=nillable)
	startup?:   #Op @go(Startup,optional=nillable)
}

// VmDeployState (deploy.go) — MACHINE-WRITTEN runtime state, never authored.
// Forward-evolving; the open `...` tail is the justified hatch for a state
// record — which makes gengotypes degrade the whole def to `map[string]any`.
// The hand Go field is a CONCRETE *VmDeployState struct (with its own nested
// state sub-types), so @go(-) suppresses the lossy map type and the faithful
// VmDeployState is hand-written in spec/hand_state_types.go (the field references it
// via @go(VmState,type=*VmDeployState)). Runtime ingress validation still uses
// this open #VmDeployState — @go(-) only affects the generated Go type.
// The hand-mirrored records #VmDeployState carries. Their Go structs live in
// spec/hand_state_types.go and are hand-written, so each def here is @go(-): the annotation
// SUPPRESSES generation for a record whose Go type is hand-written, and it is load-bearing -- with
// it removed, cue-gen emits VmKeyInjectionResolved/VmSnapshotState/EphemeralRuntime into
// spec/cue_types_gen.go and the build fails on the redeclaration against the hand-written ones.
// (#VmDeployState's OWN @go(-) is a different sentence: the open `...` tail degrades gengotypes'
// output to map[string]any, so its generated type would be lossy as well as a duplicate.)
// Every field is optional for the reason the ephemeral record states: the record is
// MACHINE-WRITTEN runtime state, so a legacy or interrupted entry must not fail validation.
// schema/hand_state_lockstep_test.go fails the moment either side gains a field the other lacks.
#VmKeyInjectionResolved: {
	smbios?:     bool
	cloud_init?: bool
} @go(-)

#VmSnapshotState: {
	name?:        string
	mode?:        string
	libvirt_name?: string
	disk_path?:   string
	description?: string
	created?:     string
	parent?:      string
	refcount?:    int
} @go(-)

// ephemeral persists the FINAL/K5 unit 6a cross-substrate ephemeral-instance lifecycle state
// (candy/plugin-deploy/ephemeral.go's RegisterEphemeralLifecycle / persistEphemeralRuntime) —
// machine-written, so EVERY field is optional to tolerate legacy/partial entries (an ephemeral
// registered before a field existed, or interrupted mid-write never has a required-field gap to
// violate). Mirrors spec.EphemeralRuntime (sdk/spec/hand_state_types.go) field-for-field.
#EphemeralRuntime: {
	id?:              string
	parent_vm?:       string
	parent_snapshot?: string
	parent_ephemeral?: string
	child_refcount?:  int
	timer_unit?:      string
	ttl_deadline?:    string
	status?:          string
	instance_name?:   string
	// deploy_address is the CLI-addressable deploy identity (the dotted tree path for a nested
	// deploy — `charly deploy del <deploy_address>`), DISTINCT from the dc.Deploy map key this
	// entry is stored under (a dot-sanitized "vm:<domain-id>" form — see
	// spec.ValidateDeploymentName + sdk/vmshared.VmDomainIdentity). RCA #2, FINAL/K5 unit 6a.
	deploy_address?:  string
} @go(-)

#VmDeployState: {
	instance_id?:                string
	disk_path?:                  string
	seed_iso?:                   string
	ssh_user?:                   string
	backend?:                    #VmBackend // "auto" persisted pre-resolution (the vm deploy lifecycle hook); krun is a resolved/selected backend
	cloud_init_rendered_digest?: string
	charly_install_strategy?:    or(_charlyInstallStrategyWord)
	// key_injection_resolved is the effective per-channel key-injection state written by the
	// vm lifecycle hook; the Go mirror is spec.VmKeyInjectionResolved.
	key_injection_resolved?: #VmKeyInjectionResolved
	// snapshot persists the snapshot records taken from this deployment; the Go mirror is
	// spec.VmSnapshotState.
	snapshot?: [...#VmSnapshotState]
	// ephemeral persists the FINAL/K5 unit 6a cross-substrate ephemeral-instance lifecycle
	// state (candy/plugin-deploy/ephemeral.go's RegisterEphemeralLifecycle /
	// persistEphemeralRuntime) — machine-written, so EVERY field is optional to tolerate
	// legacy/partial entries (an ephemeral registered before a field existed, or interrupted
	// mid-write never has a required-field gap to violate). Mirrors spec.EphemeralRuntime
	// (sdk/spec/hand_state_types.go) field-for-field. Validation-only (the Go type is
	// hand-mirrored, @go(-), matching #VmDeployState's own @go(-) at the top level).
	ephemeral?: #EphemeralRuntime
	...
} @go(-)

// #KubeVirtDeployState — the persisted runtime identity of a kind:kubevirt deploy
// (the KubeVirt analog of #VmDeployState). Written by candy/plugin-kubevirt's
// lifecycle. Validation-only (the Go type is hand-written, mirroring VmState's own
// @go(-) treatment).
#KubeVirtDeployState: {
	// cluster is the kind:kubernetes cluster template name the VM landed in.
	cluster?:      string
	kube_context?: string
	namespace?:    string
	// vm_name is the VirtualMachine CR name (domain-scoped, not the shared entity).
	vm_name?: string
	// boot_ref is the resolved boot medium (a containerDisk image ref, a DataVolume
	// name, or a PVC name) — the source of truth for idempotent re-add.
	boot_ref?: string
	// boot_kind is the source arm that produced boot_ref (container_disk |
	// data_volume | pvc | clone).
	boot_kind?: string
	ssh_user?: string
	// snapshot is the VirtualMachineSnapshot ledger (names + refcounts) for
	// teardown refcounting — the key matches the Go yaml/json tag (hand_state_types.go
	// KubeVirtDeployState.Snapshots) and the #VmDeployState.snapshot convention.
	snapshot?: [...#KubeVirtDeploySnapshot]
	// ephemeral persists the cross-substrate ephemeral-instance lifecycle state,
	// mirroring #VmDeployState.ephemeral (both mirror spec.EphemeralRuntime). The Go
	// hand type carries it as `Ephemeral *EphemeralRuntime`.
	ephemeral?: {
		...
	}
	...
} @go(-)

#KubeVirtDeploySnapshot: {
	name?:  string
	phase?: string
	refcount?: int
	...
} @go(-)

// #FirecrackerDeployState — the persisted runtime identity of a kind:firecracker
// deploy (the microVM analog of #VmDeployState / #KubeVirtDeployState). Written by
// candy/plugin-firecracker's lifecycle. Validation-only (the Go type is hand-written,
// mirroring VmState's/KubeVirtState's own @go(-) treatment).
#FirecrackerDeployState: {
	// host is the venue the microVM runs on (the local/ssh host the substrate was
	// pointed at), so an idempotent re-add lands where the previous one did.
	host?:     string
	ssh_user?: string
	// name is the per-lease microVM name (lease-scoped, not the shared entity).
	name?: string
	// The host-side artefacts of the lease: the Firecracker API socket, the vsock
	// device path, the serial-console log, and the TAP the guest NIC is attached to.
	api_sock?:   string
	vsock_path?: string
	serial_log?: string
	tap?:        string
	cni_netns?:  string
	// The guest's identity for the plan walk + teardown.
	guest_ip?:  string
	guest_mac?: string
	ssh_port?:  int
	// The resolved artefacts — the source of truth for an idempotent re-add.
	image_ref?:    string
	image_digest?: string
	kernel_ref?:   string
	// pool names the fireactions pool that owns this microVM, when one does.
	pool?: string
	// snapshot is the per-lease snapshot ledger (names + refcounts) for teardown
	// refcounting — the key matches the Go yaml/json tag (hand_state_types.go)
	// and the #VmDeployState.snapshot convention.
	snapshot?: [...#FirecrackerDeploySnapshot]
	// ephemeral persists the cross-substrate ephemeral-instance lifecycle state,
	// mirroring #VmDeployState.ephemeral.
	ephemeral?: {
		...
	}
	...
} @go(-)

#FirecrackerDeploySnapshot: {
	name?:          string
	mem_file_path?: string
	snapshot_path?: string
	snapshot_type?: string
	created?:       string
	refcount?:      int
	...
} @go(-)

// A deployment's local placement of a volume its box declares (DESIGN D-VOL-2): the local
// backing and the host location. It carries no container path and no sharing; the box owns both.
#DeployVolume: {
	name:         string & !=""
	type?:        or(_deployVolumeTypeWord)
	host?:        string & !=""
	data_seeded?: bool          @go(DataSeeded)
	data_source?: string & !="" @go(DataSource)
}
#DeploySecret: {
	name:    string & !=""
	source?: string & !=""
}
#DeployResources: {
	cpu_request?:    string & !="" @go(CPURequest)
	memory_request?: string & !="" @go(MemoryRequest)
}
#DeployExpose: {
	host?: string & !=""
	path?: string & =~"^/"
	tls?:  bool @go(TLS)
	port?: string & !=""
}
#DeployStorage: {
	name:        string & !=""
	size?:       string & !=""
	access?:     or(_volumeAccessModeWord)
	path?:       string & =~"^/"
}
#KubernetesDeploy: {
	namespace?: #EntityRef
	workload?:  or(_workloadWord)
	patches?: [...#KubernetesPatch]
	raw?: [...string]
	// helm_charts — chart releases the kustomize/helm venues install alongside the
	// generated workload. The k8sgen emitter translates each entry into a kustomize
	// `helmCharts:` overlay entry (chart→name, release→releaseName, values_files→
	// valuesFile); the vm/pod/local venues install the same releases via
	// `step:helm-release`. Field set confirmed by the Unit 1 schema spike.
	helm_charts?: [...#HelmChart]
}
#HelmChart: {
	repo?:         string
	chart!:        string
	version?:      string
	release!:      string
	namespace?:    string
	values_files?: [...string]
}
#KubernetesPatch: {
	target: {
		kind?:      string & !=""
		name?:      string & !=""
		namespace?: string & !=""
	}
	patch: string & !=""
}

#Ephemeral: (true | {
		ttl?:             #Duration
		keep_on_failure?: bool
		naming_pattern?:  string & !=""
}) @go(-) // gengotypes: hand EphemeralLifetime (spec/union_types.go)

#Preemptible: ([...(string & !="")] | {
	holds?: [...(string & !="")]
		stop?:    "shutdown"
		restore?: or(_restoreWord)
}) @go(-) // gengotypes: hand PreemptibleConfig

// ---------------------------------------------------------------------------
// Deploy IR wire (SDD conversion of the former deploy_wire.go, per the
// standing operator directive: a hand-written wire struct not yet CUE-sourced
// is conversion-in-progress, never a sanctioned exception). Shared between
// charly's core (package main) and the plugin SDK / out-of-tree plugins across
// the go-plugin process boundary on an OpExecute Invoke. Scope (an int enum +
// String() method) and ReverseOpKind (a string enum) are NAMED Go TYPES with
// behavior gengotypes cannot generate — they stay hand-written in
// spec/deploy_consts.go (mirrors the #CheckResult status.cue Status split);
// the CUE fields referencing them (`scope`/`target_scope`/`kind` below) are
// plain int/string, typed via @go(Name,type=Scope) / @go(Name,type=ReverseOpKind).
// Plain structs otherwise — gengotypes generates them faithfully, no
// disjunction needed.

// #ReverseOp is a single teardown action. Serialized into the ledger so
// uninstall can reverse a deploy without re-reading the candy manifest.
#ReverseOp: {
	kind!:  string @go(Kind,type=ReverseOpKind)
	format?: string @go(Format) // package format for package-remove (rpm/deb/pac)
	targets?: [...string] @go(Targets) // package names, file paths, env names, …
	scope?: int    @go(Scope,type=Scope) // system vs user for disambiguation
	extra?: {[string]: string} @go(Extra) // op-specific details (e.g. unit name, layer name, plugin-script body)
	// uninstall_cmd is the rendered host-venue package-removal command for a
	// ReverseOpPackageRemove op, filled at record time from the format's
	// uninstall_template by fillReverseUninstallCmds.
	uninstall_cmd?: string @go(UninstallCmd)
}

// #DeployRecord is the top-level entry in deploys/<deploy-id>.json. Lists the
// image, tag, and the ordered candy set included in this deploy (image candies +
// add_candy overlays, already topo-sorted).
#DeployRecord: {
	deploy_id!:      string @go(DeployID)
	image!:          string @go(Image)
	tag?:            string @go(Tag)
	target!:         string @go(Target) // the deploy-record key, e.g. "vm:<name>" (only VM/local deploys write a DeployRecord)
	candy?:          [...string] @go(Candy)
	deployed_at!:    string @go(DeployedAt)
}

// #CandyRecord is the per-candy ledger entry. Lists concrete artifacts
// (packages installed, files written, services enabled, env.d file created, repo
// changes) so reversal doesn't need to re-compile the plan from the candy manifest.
#CandyRecord: {
	candy!:          string @go(Candy)
	deployed_by!:    [...string] @go(DeployedBy) // set of deploy IDs
	deployed_at!:    string @go(DeployedAt)
	builder_image?:  string @go(BuilderImage)
	steps?:          [...#StepRecord] @go(Steps)          // completed steps, in install order
	reverse_ops?:    [...#ReverseOp] @go(ReverseOps)      // precomputed ops for teardown
}

// #StepRecord is a thin summary of a completed InstallStep that the ledger keeps
// for audit. Kept intentionally small — the ReverseOps list on CandyRecord is the
// source of truth for teardown.
#StepRecord: {
	kind!:         string           @go(Kind,type=StepKind) // the StepKind discriminator
	scope?:        int              @go(Scope,type=Scope)
	venue?:        int              @go(Venue,type=Venue)
	summary?:      string           @go(Summary)
	completed_at!: string           @go(CompletedAt)
	extra?:        {[string]: string} @go(Extra)
}

// #InstallPlanView is the JSON-roundtrippable wire VIEW of an InstallPlan.
#InstallPlanView: {
	deploy_id?:        string @go(DeployID)
	box?:              string @go(Box)
	version?:          string @go(Version)
	distro?:           string @go(Distro)
	candy?:            string @go(Candy)
	candies_included?: [...string] @go(CandiesIncluded)
	add_candies?: [...string] @go(AddCandies)
	builder_image?: string @go(BuilderImage)
	meta?: {[string]: string} @go(Meta)
	// steps is the serializable per-step IR — the ordered InstallStep sequence
	// the in-core InstallPlan carries, projected onto the wire union below.
	steps?: [...#InstallStepView] @go(Steps)
}

// #CacheMountView is the wire mirror of package main's CacheMountSpec.
#CacheMountView: {
	dst?:     string @go(Dst)
	sharing?: string @go(Sharing)
}

// #ArtifactView is the wire mirror of package main's ArtifactRef.
#ArtifactView: {
	container_path?: string @go(ContainerPath)
	host_path?:      string @go(HostPath)
	chown?:          bool   @go(Chown)
}

// #InstallStepView is the JSON-roundtrippable wire form of ONE InstallStep — a
// SUPERSET struct: each kind populates the subset of fields it carries, all
// optional so the wire stays compact.
#InstallStepView: {
	kind!: string @go(Kind) // the StepKind discriminator ("File","ShellHook","Op",…)

	// Derived ADVISORY fields (Scope()/Venue()/RequiresGate() results).
	scope?: int    @go(Scope,type=Scope)
	venue?: int    @go(Venue,type=int)
	gate?:  string @go(Gate)

	// payload is the OPAQUE per-kind input for an EXTERNAL (plugin-contributed)
	// step kind.
	payload?: bytes @go(Payload,type=RawBody)

	// reverse_ops is the step's host-computed teardown ops.
	reverse_ops?: [...#ReverseOp] @go(ReverseOps)

	// Shared identity / provenance.
	candy_name?: string @go(CandyName) // every kind
	candy_dir?:  string @go(CandyDir)  // Builder / Op / LocalPkgInstall

	// SystemPackagesStep + RepoChangeStep + LocalPkgInstallStep.
	format?: string @go(Format)
	// SystemPackagesStep + BuilderStep three-phase tag (int Phase: prepare/install/cleanup).
	phase?: int @go(Phase,type=int)

	// SystemPackagesStep.
	packages?: [...string] @go(Packages)
	repos?: [...{...}] @go(Repos) // each = a RepoSpec.Raw map
	options?: [...string] @go(Options)
	copr?: [...string] @go(Copr)
	modules?: [...string] @go(Modules)
	exclude?: [...string] @go(Exclude)
	keys?: [...string] @go(Keys)
	cache_mount?: [...#CacheMountView] @go(CacheMount)
	raw_install_context?: {...} @go(RawInstallContext,type=map[string]any)

	// BuilderStep.
	builder?:       string         @go(Builder)
	builder_image?: string         @go(BuilderImage)
	artifacts?: [...#ArtifactView] @go(Artifacts)
	raw_stage_context?: {...} @go(RawStageContext,type=map[string]any)
	builder_def?: #Builder @go(BuilderDef,type=*BuilderDef)
	// builder_package — the package output the builder plugin declared for this candy (aur).
	builder_package?: #BuilderPackage @go(BuilderPackage,optional=nillable)
	// local_pkg is shared by BuilderStep (aur) + LocalPkgInstallStep.
	local_pkg?: #LocalPkg @go(LocalPkg,optional=nillable)

	// OpStep + ExternalPluginStep (Op + the shared user/ctx/distro fields).
	op?:            #Op    @go(Op,type=*Op)
	ctx_path?:      string @go(CtxPath)
	resolved_user?: string @go(ResolvedUser)
	to?:            string @go(To)
	candy_vars?: {[string]: string} @go(CandyVars)
	distros?: [...string] @go(Distros)

	// FileStep.
	source?: string @go(Source)
	dest?:   string @go(Dest)
	mode?:   int    @go(Mode,type=uint32) // os.FileMode underlying value
	owner?:  string @go(Owner)

	// ServicePackagedStep + ServiceCustomStep.
	unit?:           string @go(Unit)           // packaged unit name
	name?:           string @go(Name)           // custom service name
	target_scope?:   int    @go(TargetScope,type=Scope) // both
	enable?:         bool   @go(Enable)          // both
	overrides_text?: string @go(OverridesText)   // packaged drop-in
	overrides_path?: string @go(OverridesPath)   // packaged drop-in
	prior_enabled?:  bool   @go(PriorEnabled)    // packaged
	unit_text?:      string @go(UnitText)        // custom unit body
	unit_path?:      string @go(UnitPath)        // custom unit path

	// ShellHookStep.
	env_vars?: {[string]: string} @go(EnvVars)
	path_add?: [...string] @go(PathAdd)
	env_file?: string @go(EnvFile)

	// ShellSnippetStep.
	origin?: string @go(Origin)
	shell?:  string @go(Shell)
	snippet?: string @go(Snippet)
	path_append?: [...string] @go(PathAppend)
	destination?: string @go(Destination)
	marker?:      string @go(Marker)
	use_dropin?:  bool   @go(UseDropin)
	priority?:    int    @go(Priority,type=int)

	// RepoChangeStep.
	file?:     string @go(File)
	content?:  string @go(Content)
	checksum?: string @go(Checksum)

	// LocalPkgInstallStep — a check instance's install of the build under test (D-CHK-4): the
	// package the candy installs that the charly-packaging node builds.
	package_name?: string @go(PackageName)
	version?:      string @go(Version)
	// variant is the packaging variant that builds package_name (D-CANDY-6): a check instance
	// builds that variant of the running binary (D-CHK-4).
	variant?: string @go(Variant)

	// ExtractStep — a candy's `extract:` entry materialized onto a machine venue.
	extract_source?: string @go(ExtractSource) // OCI image ref to extract from
	extract_path?:   string @go(ExtractPath)   // path in the source image (file or dir)
	extract_dest?:   string @go(ExtractDest)   // absolute destination path on the venue
}

// #DeployVenue is the venue descriptor the host puts in op.Env for an external
// deploy Invoke: the deploy's name plus the merged deploy-node env (KEY=VALUE
// lines flattened to a map).
#DeployVenue: {
	deploy_name!: string @go(DeployName)
	env?: {[string]: string} @go(Env)
	substrate?: bytes @go(Substrate,type=RawBody)
	// opts: the deploy's own serializable emit options. A substrate's walk hands them to every
	// host step it runs over the reverse channel (kit.WalkOpts), so a host step on the venue
	// honours the same --dev-local-pkg / allow-* flags the deploy was started with.
	opts?: #LifecycleOpts @go(Opts,optional=nillable)
}

// #VenueDescriptor is the SELF-CONTAINED, serializable description of a
// deploy venue's executor that a substrate LIFECYCLE plugin's
// OpPrepareVenue / OpTeardownExecutor returns (F6). K1-unblock W3 Unit B added the
// "container" kind (engine/container_name) so a plugin-constructed
// deploykit.ContainerChain venue — a single-hop *NestedExecutor{Parent:ShellExecutor{},
// Jump:{Kind:JumpContainerExec,Engine:podman|docker|containerd}}, the MOST COMMON check-runner venue — round-trips
// through kit.DescriptorFromExecutor/VenueFromDescriptor exactly like "shell"/"ssh" already do.
// This does NOT generalize to arbitrary N-hop composition (a genuinely multi-hop NestedExecutor
// still degrades to the zero descriptor, unchanged) — it closes the one enumerable, well-known
// single-hop shape ContainerChain always produces.
#VenueDescriptor: {
	kind!: string @go(Kind) // "shell" | "ssh" | "container"
	user?: string @go(User)
	host?: string @go(Host)
	port?: int    @go(Port,type=int)
	args?: [...string] @go(Args)
	connect_timeout?: int @go(ConnectTimeout,type=int)
	// engine/container_name are set ONLY for kind "container": the container engine
	// ("podman"/"docker"/"containerd", carried as DATA on the jump) and the target container
	// name ContainerChain jumps into.
	engine?:         string @go(Engine)
	container_name?: string @go(ContainerName)
}

// #Diagnostic is one finding from a plugin kind's deep OpValidate check (F7/C8).
#Diagnostic: {
	severity?: string @go(Severity) // "error" | "warning" (empty → error)
	message!:  string @go(Message)
	path?:     string @go(Path)
}

// #Diagnostics is the OpValidate reply. HasErrors() is a pure Go METHOD — CUE
// cannot express it — and stays hand-written in spec/deploy_methods.go.
#Diagnostics: {
	items?: [...#Diagnostic] @go(Items)
}

// #StructuralKindLoadEnv is the OpLoad invocation context (op.Env) the host
// threads to a STRUCTURAL class:kind plugin (F5 authored-member input-threading).
//
// BOTH channels are OPAQUE BYTES (D-SCH-7): a wire shape never carries an authored body
// type. A plugin that needs a field decodes the bytes into its own CUE-declared value or
// the contract's projection; it never receives the authored node itself.
#StructuralKindLoadEnv: {
	members?: {[string]: bytes} @go(Members,type=map[string]RawBody)
	// standalone is the host-pre-decoded CANONICAL node channel (candy/plugin-substrate,
	// candy/plugin-candy).
	standalone?: #StandaloneLoad @go(Standalone,optional=nillable)
}

// #StandaloneLoad carries a structural kind's host-pre-decoded canonical node AS BYTES.
// Shape names which body the bytes are; every arm rides the ONE opaque carrier.
#StandaloneLoad: {
	shape!: string @go(Shape) // "deploy" | "template" | "candy-image" | "candy-layer"
	body?:  bytes  @go(Body,type=RawBody)
}

// #KubernetesDeployVenue is the preresolved deploy:kubernetes substrate payload the host's
// kubernetes deploy preresolver produces in DeployVenue.Substrate and the
// candy/plugin-kube deploy:kubernetes provider decodes.
#KubernetesDeployVenue: {
	overlay_path!: string @go(OverlayPath) // <root>/overlays/<inst> — the `kubectl apply -k` argument
	tree_root?:    string @go(TreeRoot)    // <root> = .opencharly/k8s/<name> — removed at teardown
	kube_context?: string @go(KubeContext) // kind:kubernetes template's kubeconfig_context → `kubectl --context` (empty → current-context)
	// kubeconfig is the kind:kubernetes template's kubeconfig FILE → `kubectl --kubeconfig`
	// (empty → the ambient $KUBECONFIG / ~/.kube/config). A context name alone cannot address
	// an externally-managed cluster's per-cluster kubeconfig, so the file rides the venue
	// beside the context and the apply honours both.
	kubeconfig?:  string @go(Kubeconfig)
	deploy_name?: string @go(DeployName) // for plugin-side log messages
}

// #KindclusterDeployVenue is the preresolved deploy:kindcluster substrate payload the
// kindcluster deploy preresolver produces in DeployVenue.Substrate and the
// candy/plugin-kube deploy:kindcluster provider decodes. Mirrors #KubernetesDeployVenue (R3),
// plus the kind-specific facts (cluster name, resolved engine → KIND_EXPERIMENTAL_PROVIDER,
// the node-image digest pin) the create leg needs.
#KindclusterDeployVenue: {
	cluster_name!: string @go(ClusterName) // kind cluster name (also the node-container name prefix)
	provider!:     string @go(Provider)    // KIND_EXPERIMENTAL_PROVIDER (kind's own words docker|podman|nerdctl; charly maps containerd → nerdctl at the edge)
	node_image!:   string @go(NodeImage)   // digest-pinned kindest/node image
	// cluster_config is the egress-validated rendered kind Cluster config YAML (the
	// `kind create cluster --config` argument). Rendered + validated plugin-side.
	cluster_config!: bytes @go(ClusterConfig,type=RawBody)
	kube_context?:   string @go(KubeContext) // kubeconfig context → `kubectl --context` (empty → `kind-<cluster_name>`)
	overlay_path?:   string @go(OverlayPath) // optional workload: <root>/overlays/<inst> — the `kubectl apply -k` argument
	tree_root?:      string @go(TreeRoot)    // optional workload: <root> = .opencharly/k8s/<name> — removed at teardown
	deploy_name?:    string @go(DeployName)  // for plugin-side log messages
}

// #DeployReply is the structured result an external deploy provider returns
// from an OpExecute Invoke: the teardown ops the host records into the
// ledger, plus a provenance record.
#DeployReply: {
	reverse_ops?: [...#ReverseOp] @go(ReverseOps)
	record!: #DeployReplyRecord @go(Record)
}

// #DeployReplyRecord names the ledger CandyRecord the host writes for an
// external deploy: the logical candy whose ReverseOps drive teardown, plus
// its version.
#DeployReplyRecord: {
	candy!:   string @go(Candy)
	version?: string @go(Version)
}
#Iterate: {
	agent?: [...(string & !="")]
	sandbox!:           string & !=""
	plateau_iteration?: int & >=0 @go(PlateauIteration,type=int)
	prompt?:            string
	note?:              bool @go(,type=*bool)
	env?:               #StrMap
	mcp_endpoint?:      string @go(MCPEndpoint,type=*string)
}

// #OCIEmitStepParams is the plain-Go param struct the pod-overlay candy marshals into a
// HostBuild("step-emit", #StepEmitRequest{Word:"oci-emit-step", Payload:<#OCIEmitStepParams>})
// per install step (promoted from sdk/deploykit — #55 import-purity, Cone V value-vocabulary).
// Dir is the project dir the host "oci-emit-step" emitter uses to look up the cached overlay
// buildEngineContext (a live *Generator/DistroDef/BuilderConfig/Box cannot cross the wire);
// StepView is the step's wire form (StepToView) and PlanView the step's plan wire form — the
// host reconstructs both (StepFromView/PlanFromView) then calls ociEmitStep, returning the
// rendered Containerfile fragment. StepView/PlanView are required (always set by the caller);
// Dir is optional (empty for the non-overlay per-step emit path).
#OCIEmitStepParams: {
	dir?:       string           @go(Dir)
	step_view!: #InstallStepView @go(StepView)
	plan_view!: #InstallPlanView @go(PlanView)
}

// #SaveDeployStateInput holds the deployment parameters SaveDeployState persists to charly.yml
// (promoted from sdk/deploykit — #55 import-purity, Cone V value-vocabulary; the SaveDeployState
// FUNCTION stays in deploykit). Every field is a spec/stdlib type. The deploy candies
// (plugin-deploy-pod, plugin-fleet) pass it DIRECTLY to deploykit.SaveDeployState plugin-side
// (#55 K4 — no host seam carries it across the wire anymore; the fields are ephemeral
// in-operation, never persisted as-is — the node-form marshal writes only the resulting entry).
#SaveDeployStateInput: {
	env?: {[string]: string} @go(Env)
	clean_env?: bool   @go(CleanEnv) // true = replace env map; false = merge (upsert by key)
	env_file?:  string @go(EnvFile)
	network?:   string @go(Network)
	security?:  #Security @go(Security,optional=nillable)
	volume?: [...#DeployVolume] @go(Volume)
	sidecar?: {[string]: bytes} @go(Sidecar,type=map[string]RawBody)
	tunnel?: #Tunnel @go(Tunnel,type=*TunnelYAML)
	// publish: the deployment's authored publication overrides (D-PUB-1), persisted like volume and
	// env; nil leaves the entry's publish untouched. The realized side is publication (below).
	publish?: {[string]: #Publication} @go(Publish,type=map[string]Publication)
	// mount: the deployment's mount placements (D-VOL-2), persisted as the per-host entry's `mount:`
	// like publish; nil leaves the entry's mount untouched.
	mount?: {[#Name]: #Mount} @go(Mount,type=map[string]Mount)

	// secret_names lists env var names declared as secret_accepts / secret_requires on the image;
	// saveDeployState defensively strips any matching KEY=VAL entries from both the input Env and
	// the existing persisted entry before writing.
	secret_names?: [...string] @go(SecretNames)

	// Disposable + Lifecycle classification (see /charly-internals:disposable).
	set_disposable?: bool   @go(SetDisposable)
	disposable?:     bool   @go(Disposable)
	set_lifecycle?:  bool   @go(SetLifecycle)
	lifecycle?:      string @go(Lifecycle)

	// Box + Target — the schema-required fields per the require-image cutover. Written when non-empty
	// AND when the existing entry doesn't already have a value (don't clobber operator-authored refs).
	box?:    string @go(Box)
	target?: string @go(Target)

	// resolved_image is the concrete overlay image ref produced by a pod deploy's add_candy: overlay
	// build, persisted by PrepareVenue so config/start deploy EXACTLY that overlay.
	resolved_image?: string @go(ResolvedImage)

	// publication is the deployment's realized publications (D-PUB-3), written whenever non-nil.
	publication?: {[string]: #PublicationRecord} @go(Publication,type=map[string]PublicationRecord)

	// engine is the deploy node's authored container-engine selector, carried through the
	// PrepareVenue state patch so the per-host entry remembers the engine the deploy was added
	// for. `charly config` / `charly start` resolve their run mode from the per-host entry, so a
	// selector that never reaches it is silently replaced by the host-wide engine.run
	// (opencharly/charly#1109: a `pod:` deploy authored `engine: containerd` persisted only
	// resolved_image, then config emitted a podman quadlet and start ran /usr/bin/podman).
	// Empty means the deploy selected no engine at its own level; the write is skipped, never a
	// clear, so an operator-added selector is preserved.
	engine?: #EngineName @go(Engine)

	// vm_state + vm_cross_ref — the vm substrate's persisted runtime state + the kind:vm cross-ref,
	// shipped by the externalized vm plugin's PrepareVenue reply as the generic State patch.
	vm_state?:     #VmDeployState @go(VmState,type=*VmDeployState)
	vm_cross_ref?: string         @go(VmCrossRef)

	// kubevirt_state — the kind:kubevirt substrate's persisted venue identity (cluster/
	// context/namespace + the VM name + the managed port-forward local port), shipped by
	// plugin-kubevirt's PrepareVenue as the generic State patch — the kubevirt analogue of
	// vm_state (deploykit.SaveDeployState writes it whenever non-nil).
	kubevirt_state?: #KubeVirtDeployState @go(KubeVirtState,type=*KubeVirtDeployState)
	// firecracker_state — the persisted runtime identity of a kind:firecracker deploy
	// (the microVM analog of vm_state/kubevirt_state): the host venue, the per-lease
	// microVM name, the host-side artefacts (API socket, vsock path, serial log, TAP),
	// the guest's address and the resolved artefacts — the source of truth for
	// idempotent re-add and teardown. Written by candy/plugin-firecracker's lifecycle.
	firecracker_state?: #FirecrackerDeployState @go(FirecrackerState,type=*FirecrackerDeployState)

	// Resource-arbitration axis: the holder-side Preemptible block + the claimant-side
	// requires_exclusive / requires_shared token lists. Persisted so a deploy/bed MEMBER round-trips
	// its arbiter role through the per-host overlay. Written when non-empty.
	preemptible?: #Preemptible @go(Preemptible,type=*PreemptibleConfig)
	requires_exclusive?: [...string] @go(RequiresExclusive)
	requires_shared?: [...string] @go(RequiresShared)
}

// --- vocabulary tables (S3) --------------------------------------------------
// Every closed set of words is a table keyed by word, `<x>Word` is derived from it,
// and the enum an author meets is `or(<x>Word)` — so the table and the enum cannot
// disagree and a new word is ONE row here. `@vocab` names the owner (§3.1): these
// sets are compiled into THIS contract module, so the owner is `spec`.
//
// Each table is named after its word when that name is unique in the schema, and
// `<definition><Field>` when it is not; the comment above it names its site.

// #DeployTraits.venue
_venue: {container: {}, ssh: {}, shell: {}, parent: {}, kubevirt: {}, none: {}} @vocab(spec)
_venueWord: [for w, _ in _venue {w}]
// #DeployTraits.selectors
_selectors: {engine: {}, backend: {}, rootful: {}} @vocab(spec)
_selectorsWord: [for w, _ in _selectors {w}]
// #DescentDescriptor.transport
_descentDescriptorTransport: {none: {}, "container-exec": {}, ssh: {}, reject: {}} @vocab(spec)
_descentDescriptorTransportWord: [for w, _ in _descentDescriptorTransport {w}]
// #Deploy.target
_target: {
	pod: {}
	vm: {}
	kubernetes: {}
	local: {}
	kindcluster: {}
	kubevirt: {}
	firecracker: {}
} @vocab(spec)
_targetWord: [for w, _ in _target {w}]
// #Deploy.kind
_deployKind: {service: {}, daemon: {}, batch: {}, scheduled: {}, oneshot: {}} @vocab(spec)
_deployKindWord: [for w, _ in _deployKind {w}]
// #Deploy.restart
_deployRestart: {always: {}, "on-failure": {}, never: {}} @vocab(spec)
_deployRestartWord: [for w, _ in _deployRestart {w}]
// #Deploy.update_gate
_updateGate: {full: {}, "restart-only": {}, skip: {}} @vocab(spec)
_updateGateWord: [for w, _ in _updateGate {w}]
// #Deploy.lifecycle
_lifecycle: {
	scratch: {}
	dev: {}
	test: {}
	qa: {}
	staging: {}
	prod: {}
	custom: {}
} @vocab(spec)
_lifecycleWord: [for w, _ in _lifecycle {w}]
// #Member.position
_position: {"deploy-level": {}, "in-substrate": {}} @vocab(spec)
_positionWord: [for w, _ in _position {w}]
// #Tunnel.provider
_provider: {tailscale: {}, cloudflare: {}} @vocab(spec)
_providerWord: [for w, _ in _provider {w}]
// #VmDeployState.charly_install_strategy
_charlyInstallStrategy: {auto: {}, scp: {}, url: {}, skip: {}} @vocab(spec)
_charlyInstallStrategyWord: [for w, _ in _charlyInstallStrategy {w}]
// #DeployVolume.type
_deployVolumeType: {volume: {}, bind: {}, encrypted: {}} @vocab(spec)
_deployVolumeTypeWord: [for w, _ in _deployVolumeType {w}]
// #DeployStorage.access — the volume's ACCESS MODE (single-writer / many-readers / many-writers).
// Named `_volumeAccessMode`, not `_access`: DESIGN.cue spends `_access` on the §17.7 VENUE accesses
// (exec, copy, log, console, display, forward, power), and one name cannot mean two closed sets.
_volumeAccessMode: {"single-writer": {}, "many-readers": {}, "many-writers": {}} @vocab(spec)
_volumeAccessModeWord: [for w, _ in _volumeAccessMode {w}]
// #KubernetesDeploy.workload
_workload: {
	"Deployment": {}
	"StatefulSet": {}
	"DaemonSet": {}
	"Pod": {}
	"Job": {}
	"CronJob": {}
} @vocab(spec)
_workloadWord: [for w, _ in _workload {w}]
// #Preemptible.restore
_restore: {always: {}, "on-success": {}} @vocab(spec)
_restoreWord: [for w, _ in _restore {w}]
