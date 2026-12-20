package schema


// deployment_kind.cue — the lifecycle shapes a deployment kind answers (DESIGN §4.2, §14.3), PORTED
// from DESIGN.cue, not re-designed: `realize`, `transition`, `status`, `log`, `capture`, `restore`,
// `grant`, `admit` and `activate`. The NAMES and the FIELD SETS are DESIGN.cue's.
//
// `#RealizeInput` and `#AdmitInput` are not here: both take DESIGN's `#RealizationFields`, whose
// `binding` list is `#Binding` (D-CAP-9), and the schema package declares that shape with the
// capability table's `bound` column.
//
// `#VenueOutput` (venue.cue), `#ArtifactRef` (build_artifact.cue) and `#Action` (action.cue) are
// the shapes these reference; each is declared once, in its own file.

// A node's state; a `transition` targets a state whose row is a `target`. `paused` is a run waiting
// for the answer to its ask (D-FLOW-3): entered by asking and left by answering, never commanded, so
// its row is no target.
#StateRow: {target: *false | bool} @owner(core) @go(-)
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
