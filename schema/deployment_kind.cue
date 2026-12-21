package schema

import "list"

// deployment_kind.cue — the deployment kinds: one row per kind with the fields that create it
// (D-DEP-6, D-NEST-2), and the lifecycle shapes a kind answers:
// `realize`, `transition`, `status`, `log`, `capture`, `restore`, `grant`, `admit` and `activate`.
// The shapes carry DESIGN.cue's names and field sets.
//
// `#RealizeInput` and `#AdmitInput` (method_shapes.cue), `#VenueOutput` (venue.cue), `#ArtifactRef`
// (build_artifact.cue) and `#NodeInput` (node_input.cue) are each declared once, in their own file.

// One row of the node-state vocabulary; a `transition` targets a state whose row has `target: true`.
// `paused` is a run waiting for the answer to its ask (D-FLOW-3): entered by asking and left by
// answering, never commanded, so its row is no target.
#StateRow: {target: *false | bool} @owner(core)
_state: [#Word]: #StateRow
_state: {absent: {target: true}, stopped: {target: true}, running: {target: true}, failed: {}, paused: {}} @vocab(spec)
_stateWord: [for w, _ in _state {w}]
_targetStateWord: [for w, r in _state if r.target {w}]

#RealizeOutput: {venue!: #VenueOutput} @owner(core)

// M5: one method moves a deployment to a target state — running, stopped, or absent (destroyed).
#TransitionInput: {#NodeInput..., to!: or(_targetStateWord)} @owner(core)

// What a kind observes. A revision is a digest (P3): admitted (validated, no effect), then active.
#StatusOutput: {
	state!:    or(_stateWord)
	revision?: #Digest
	admitted?: #Digest
	message?:  #Text
} @owner(core)

// validate without effect, then make the admitted revision active
#AdmitOutput:   {revision!: #Digest, diagnostic: [...#Diagnostic]} @owner(core)
#ActivateInput: {identity!: #Ref, revision!: #Digest} @owner(core)

#LogInput: {#NodeInput..., follow: *false | bool} @owner(core)

// M5: a capture takes the deployment's filesystem, or also its processes; restore returns a
// deployment to a capture it took.
#CaptureInput:  {#NodeInput..., capture: *"filesystem" | or(_captureWord)} @owner(core)
#CaptureOutput: {artifact!: #ArtifactRef, process?: #Digest} @owner(core)
#RestoreInput:  {#NodeInput..., artifact!: #ArtifactRef, process?: #Digest} @owner(core)

#GrantInput:  {#NodeInput..., need?: #Need, use?: #Use} @owner(core)
#GrantOutput: {item: [...#GrantItem]} @owner(core)
// One granted item. A grant that holds a host resource names it and the lease mode its mechanism
// imposes (its driver row's `grant`); core leases it at the stricter of that mode and the need's
// request (D-HW-8).
#GrantItem: {
	need!:  #Text
	grant!: #Opaque // S10: the kind's own grant record
	lease?: #Lease
} @owner(core)
#Lease: {resource!: #Name, mode!: or(_leaseModeWord)} @owner(core)

// The fields every deployment kind shares.
#DeploymentFields: { // D-DRV-2: no driver field — the driver is the local document's
	description!: #Text
	step?:        [...#DeploymentStep]
	disposable:   *false | bool
	preemptible:  *false | bool
	resume:       *"always" | "on_success" // D-HW-4: when a preemptible holder a lease stopped is started again
	update_gate:  *"full" | or(_updateGateWord)
	concurrency:  *1 | #Count // how many alongside nodes realize at once (D-NEST-5)
	instrument?:  {[#Name]: #Instrument} // recordings attached to the run
	ephemeral?:   #Ephemeral
	need?:        #Need
	use?:         #Use
	provide?:     #Provide // what it sets for its box and the nodes inside it (D-CAP-3)
} @owner(core)
#Ephemeral: {ttl!: #Duration} @owner(core)

// What a deployment kind takes inside its body: `require:` candies (D-DEP-2).
#ContentFields: {require?: #RefSet @ref(candy)} @owner(candy) // D-DEP-2

// The fields a node of each kind writes to create it where it is written (D-DEP-6). A pod and a vm
// are created from a box or a source and publish the endpoints it provides (D-VAL-13).
#MachineFields: { // D-DEP-1, D-DEP-7: pod and vm share one field set; publishing and mounting belong to them only
	from!:     #Ref @ref(box, source, pod, vm) // from a pod or vm, it is an instance of that deployment (D-DEP-9)
	publish?:  {[#Name]: #Publication} @covers(provide=endpoint) // D-DEF-6: its entry default covers the provided endpoints
	mount:     *{default: {}} | {[#Name]: #Mount} @covers(declare=mount) // D-VOL-2, D-DEF-6: covers the candies' declared mount points; the schema default mounts every one
	placement?: #Placement             // D-DEP-1: where a cluster it is a guest of places it
	config?:  #Opaque // D-HW-5: what the BOUND driver's plugin understands, which this document never types
} @owner(core)
#KubernetesFields: {
	from?: #Ref @ref(kubernetes) // D-DEP-9: an instance of another created cluster
	node?: {[#Name]: #ClusterNode}
	// The cluster's own policy, and the defaults it supplies to its workloads (D-DEF-2).
	default?:            #NodeDefault     // e.g. a workload's placement where it names none
	admission_policy?:   [...#Name]       // the policy names the cluster enforces on admission
	kubeconfig_context?: #Name            // the context this cluster's kubeconfig selects
	storage?:            #ClusterStorage  // the default storage the cluster provisions from
	ingress?:            #ClusterIngress  // the reach path a workload's service takes
	kubeconfig?:         #HostPath // the kubeconfig FILE this cluster is reached through; `kubeconfig_context` selects a context inside it
	kubevirt?:           #ClusterKubeVirt // the KubeVirt platform this cluster offers a guest `vm` written inside it
	label?:              {[#Name]: #Text} // a label the cluster adds to every object it applies
	annotation?:         {[#Name]: #Text} // an annotation the cluster adds to every object it applies
} @owner(kubernetes)
#ClusterStorage: {name?: #Name} @owner(kubernetes) // the storage provisioner a claim gets when it names none
#ClusterIngress: {name?: #Name, issuer?: #Name} @owner(kubernetes) // the ingress provisioner, and the cert issuer that signs for it
#ClusterKubeVirt: { // the platform a KubeVirt guest -- a `vm` written inside a `kubernetes` body -- resolves its cluster side from
	enabled?:             bool   // whether KubeVirt is available here; the cluster's keeper does the install
	cdi?:                 bool   // whether CDI is installed -- a data-volume boot needs it
	cdi_namespace?:       #Name
	emulation?:           bool   // run software emulation on a node without /dev/kvm
	volume_snapshot?:     #Name  // the policy a VirtualMachineSnapshot resolves through
	virtctl?:             #Text  // the virtctl release the cluster's keeper installs
} @owner(kubernetes)
#ClusterNode: {
	control_plane: *false | bool
	image?:        #Ref @ref(source, box) // D-SRC-3: this node's image, a source or box of the load, where it differs from the deployment's `from:`
	port?:         #ClusterPort // an extra port the cluster maps into the node -- the ingress/NodePort reach path
} @owner(kubernetes)
// A port the cluster maps into a node: the container port and the host port the reach path publishes.
#ClusterPort: {container!: #Port, host: *0 | #Port} @owner(kubernetes)
#LocalFields: {
	// The host install's own gates: what this machine lets a deploy do to it.
	install_opt?: #LocalInstallOpt
	env?:         {[#EnvName]: #Text}
} @owner(local)
#LocalInstallOpt: {
	with_service?:      bool // install and start the deployment's services
	allow_repo_change?: bool // let the host's package repository be changed
	allow_root_task?:   bool // let a step run as root
	skip_incompatible?: bool // keep going past a package the host cannot satisfy
	verify?:            bool // verify the install after it lands
	builder_image?:     #Ref @ref(box, source) // D-SRC-3: the box or source the host build runs in
} @owner(local)
#AgentFields: {
	from!:   #Ref @ref(box, source) // the agent is deployed from a box, like any machine
	config?: #Opaque                // the agent runtime's own configuration (D-PAT-1)
} @owner(core)

// One row per deployment kind (D-DEP-1, D-NEST-2). `create` is what creating it takes;
// `connect` the venues it may be reached through instead (D-DEP-6); `top` how a top-level or
// alongside node of it is placed — created, connected or either (D-NEST-6); an inner node is always
// created where it is written. `admit` is what its body holds inside it, `beside` what may stand
// beside it, and `content` whether it takes `require:` candies. `host` is what an inner node of the
// kind needs from the deployment it is written in: written inside one, it is that deployment's need,
// derived from tree position and never authored (D-NEST-7).
_placement: {create: {}, connect: {}} @vocab(spec)
_placementWord: [for w, _ in _placement {w}]
#DeploymentKindRow: {
	create!:  _
	connect:  [...or(_venueWord)]
	top:      [...or(_placementWord)] & list.UniqueItems()
	admit:    [...string]
	beside:   [...string]
	content:  *false | bool
	host?:    #Need // D-NEST-7: host capabilities only
	// A connected deployment that ALSO carries the fields its kind defines for creating it: a local
	// deployment installs onto the host it reached, so its install gates are not a create-only matter.
	connect_create: *false | bool
} @owner(core)
// D-NEST-7: what a container engine and a hypervisor need from the deployment they run in. An
// inner `kubernetes` is always created, so it runs its nodes on a container engine there.
_#EngineHost:     {device: {fuse: _, tun: _}, isolation: {userns: _}} @owner(core)
_#HypervisorHost: {device: {kvm: _, vhost_net: _}} @owner(core)
_deploymentKind: [#Word]: #DeploymentKindRow
_deploymentKind: {
	pod:        {create: #MachineFields, top: ["create"], admit: ["pod", "vm", "local", "kubernetes", "agent", "volume"], beside: ["pod", "vm", "local"], host: _#EngineHost}
	vm:         {create: #MachineFields, top: ["create"], admit: ["pod", "vm", "local", "kubernetes", "agent", "volume"], beside: ["pod", "vm", "local"], host: _#HypervisorHost}
	kubernetes: {create: #KubernetesFields, connect: ["kube"], top: ["create", "connect"], admit: ["pod", "vm", "agent"], host: _#EngineHost}
	local:      {create: #LocalFields, connect: ["shell", "ssh", "kvm"], top: ["connect"], admit: ["candy", "kubernetes"], content: true, connect_create: true}
	agent:      {create: #AgentFields, top: []}
	volume:     {create: #VolumeFields, top: ["create"]}
} @vocab(spec)
_deploymentKindWord: [for w, _ in _deploymentKind {w}]
