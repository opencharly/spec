package schema

import "list"

// deployment_kind.cue — what every deployment kind shares: the row its plugin adds to the
// deployment-kind table (D-NEST-2, D-DEP-6), the fields core owns, and the lifecycle shapes a kind
// answers:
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

// D-VOL-8: a deployment is entered through its venue; a volume has a place instead.
#RealizeOutputAlt: {
	venue:  {venue!: #VenueOutput}
	volume: {volume!: #VolumePlace}
} @owner(core) @go(-)
#RealizeOutput: or([for _, a in #RealizeOutputAlt {a}]) @go(RealizeOutput,type=RealizeOutputWire)
#VolumePlaceAlt: {
	directory:     {directory!: #Directory}
	engine_volume: {engine_volume!: #Text}
} @owner(core) @go(-)
#VolumePlace: or([for _, a in #VolumePlaceAlt {a}]) @go(VolumePlace,type=VolumePlaceWire)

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

// D-VENUE-1: a copy goes one way, and its files travel on the call's stream as one tar archive.
#CopyFieldsAlt: {
	into: {into!: #AbsPath}
	from: {from!: #AbsPath}
} @go(-) @owner(core)
#CopyFields: or([for _, a in #CopyFieldsAlt {a}]) @go(-)
#CopyInput: {#NodeInput..., #CopyFields...} @go(-) @owner(core) // gengotypes: hand-written CopyInput (spec/union_types.go)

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
	grant!: #Opaque // S10: the driver's own grant record
	lease?: #Lease @go(Lease,optional=nillable)
} @owner(core)
#Lease: {resource!: #Name, mode!: or(_leaseModeWord)} @owner(core)
// The `grant` store (§4.6, D-VAL-31): a deployment's host needs and uses against its driver. Every entry names the
// node that wrote the need or use (D-HW-2).
#GrantKey:      {identity!: #Ref} @owner(core)
#GrantReported: {#GrantItem..., node!: #Ref} @owner(core)
#GrantNamed:    {need!: #Text, node!: #Ref} @owner(core) // `need` names a need or a use, as in a `#GrantItem`
#GrantReport:   {item: [...#GrantReported], unbound: [...#GrantNamed], unmet: [...#GrantNamed]} @owner(core)
// #PublicationSet is the value of the `publication` store: the address each published endpoint of a deployment is
// reached at, by the name of the endpoint (D-PUB-4).
#PublicationSet: {[#Name]: #Address} @owner(core)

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
	ephemeral?:   #Ephemeral @go(,type=*Ephemeral)
	need?:        #Need
	use?:         #Use
	provide?:     #Provide // what it sets for its box and the nodes inside it (D-CAP-3)
} @owner(core)
#Ephemeral: {ttl!: #Duration @go(TTL)} @owner(core)

// The fields that create a node where it is written (D-DEP-6), for the kinds core owns them of; the
// others are in the module of the plugin that serves the kind (D-SCH-3). A pod and a vm are created
// from a box or a source and publish the endpoints it provides (D-VAL-13).
#MachineFields: { // D-DEP-1, D-DEP-7: pod and vm share one field set; publishing and mounting belong to them only
	from!:     #Ref @ref(box, source, pod, vm) // from a pod or vm, it is an instance of that deployment (D-DEP-9)
	publish?:  {[#Name]: #Publication} @covers(provide=endpoint) // D-DEF-6: its entry default covers the provided endpoints
	mount:     *{default: {}} | {[#Name]: #Mount} @go(Mount,type=map[string]Mount) @covers(declare=mount) // D-VOL-2, D-DEF-6: covers the candies' declared mount points; the schema default mounts every one
	placement?: #Placement             // D-DEP-1: where a cluster it is a guest of places it
	config?:  #Opaque // S10, D-HW-5: what the BOUND driver's plugin understands, which this document never types
} @owner(core)
#AgentFields: {
	from!:   #Ref @ref(box, source) // the agent is deployed from a box, like any machine
	config?: #Opaque                // S10: the agent runtime's own configuration (D-PAT-1)
} @owner(core)

// The row of one deployment kind (D-DEP-1, D-NEST-2), written by the plugin that serves it (D-PAT-2).
// `create` is what creating it takes; `connect` the venues it may be reached through instead
// (D-DEP-6); `top` how a top-level or alongside node of it is placed — created, connected or either
// (D-NEST-6); an inner node is always created where it is written. `admit` is what its body holds
// inside it, `beside` what may stand beside it, `drive` the kinds it admits whose inner nodes the
// driver of its own node drives (D-DRV-1), and `content` whether it takes `require:` candies.
// `host` is what an inner node of the kind needs from the deployment it is written in: written inside
// one, it is that deployment's need, derived from tree position and never authored (D-NEST-7).
_placement: {create: {}, connect: {}} @vocab(spec)
_placementWord: [for w, _ in _placement {w}]
#DeploymentKindRow: {
	create!:  _
	connect:  [...or(_venueWord)]
	top:      [...or(_placementWord)] & list.UniqueItems()
	admit:    [...string]
	beside:   [...string]
	drive:    [...or(admit)] @go(,type=[]string)
	content:  *false | bool
	host?:    #Need // D-NEST-7: host capabilities only
	// A connected deployment that ALSO carries the fields its kind defines for creating it: a local
	// deployment installs onto the host it reached, so its install gates are not a create-only matter.
	connect_create: *false | bool
} @owner(core)

// What a container engine needs from the deployment it runs in (D-NEST-7): the `host` of the row of
// each kind that runs on one. A `kubernetes` inside another deployment is always created, so it runs
// its nodes on an engine there.
#EngineHost:   {device: #EngineDevice, isolation: {userns: _}} @go(-) @owner(spec)
#EngineDevice: {fuse: _, tun: _} @go(-) @owner(spec)
