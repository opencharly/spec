// The plan step, as DESIGN.cue writes it (D-VERB-5, D-VERB-1, D-DEP-8, D-CANDY-9).
package schema

import "list"

#StepFields: {
	id?:     #Name
	run_as?: #Name
	timeout: *"60s" | #Duration
} @go(-)

// A check step without its verb: the loader unifies it with the one verb arm the step names.
#CheckFields: {
	check!: #Text
	#StepFields...
	retry?:      #Retry
	on?:         #CheckOn
	exit_status: *0 | int
	stdout?:     #Matcher
	stderr?:     #Matcher
	expect_non_zero?: bool // the command must FAIL: assert any non-zero exit
	skip_exit?:  int        // the code that means "ran nothing", so the step is skipped rather than failed
} @go(-)

// A run step does one thing: it runs a command, or it renders a document. Exactly one, never both.
// D-IR-8: who runs it: `scope`, or a `run_as` by name, never both (D-VAL-33). A check takes no `scope`.
#RunFields: {guard!: #Guard, background?: bool, scope?: #ScopeWord, #StepFields...} @go(-)

// D-VERB-5: a run step either runs a command or renders a document, and the arms below enumerate the
// choice so it is enforced rather than described.
#RunCommand: {run!: #Text, command!: #Text, #RunFields...} @go(-)

#RunRender:  {run!: #Text, render!: #Render, #RunFields...} @go(-)

// The document a run step renders: the schema it is checked against, the value the schema shapes, and
// where it is written. `config` is S10's open struct because the value map is the schema's, not ours.
#RenderFields: {
	config!:  #Opaque   // the value map, shaped by the schema or filled into the skeleton // S10: the fields are that document's
	out!:     #AbsPath  // where the rendered document is written
	var?:     {[#Name]: #Text} // the substitutions the render is given, by name
	format?:  *"yaml" | "json" // the document format
	strict?:  bool      // fail the step when the document does not satisfy its source
	report?:  #Opaque   // the report the render emits // S10: the report format is the renderer's
}

// A render starts from a SCHEMA or from a SKELETON, never both: the same choice, made once.
#RenderAlt: {
	schema:   {schema!: #Text, #RenderFields...}      // a document checked against a schema
	skeleton: {skeleton!: #AbsPath, #RenderFields...} // a file the render fills in
} @go(-)

#Render: or([for _, a in #RenderAlt {a}]) @go(-)

// What a harness is shown besides the deployment's state: the venue accesses it may read.
// A per-call model override: the harness node carries the default, a step may narrow it for one call.
// What a run may reuse: the directory it keeps, the key that identifies a result, and the field of the
// reply the key is read from.
#AgentCache: {path!: #HostPath, key!: #Text, field?: #Text} // D-STORE-13: a host directory

#Llm: {base_url?: #Text, model?: #Text, timeout?: #Duration, request?: #Opaque} // S10: the request body is the model server's shape

// the media types a harness is shown; the external identifier is the row's native (D-NAME-3)
_imageType: [#Word]: #NativeRow
_imageType: {png: {native: "image/png"}, jpeg: {native: "image/jpeg"}, webp: {native: "image/webp"}, gif: {native: "image/gif"}} @vocab(spec)
_imageTypeWord: [for w, _ in _imageType {w}]
#HarnessStepFields: {
	harness?:  #Ref @ref(harness)
	evidence?: [...or(_accessWord)] & list.UniqueItems()
	fail_on?:  [...#Name] // the outcome names that count as a failure; anything else is a pass
	artifact?: #AbsPath // the image the harness is shown; a judgement about a screen is still a harness step
	image?:    [...#AbsPath] // further images shown beside `artifact`
	mime?:     or(_imageTypeWord) // what the images are
	expect?:   #Matcher // what the reply must match, in the one matcher vocabulary
	llm?:      #Llm // this call's model and request knobs, where they differ from the harness node's
	skill?:    [...#Ref] // the skills the run is given, by name
	tool?:     [...#Text] // the tools it may call
	output?:   {[#Name]: #Opaque} // the reply contract, per output name // S10: the shape is the caller's
	turn?: #Count // the turn ceiling for this run
	cache?:    #AgentCache // reuse of a committed result between runs
	checkout?: [...#Repo] // the repositories placed before the run
	redo?:     #Redo      // what to do when the step fails: re-run it, and when to escalate
	#StepFields...
} @go(-)

// The redo policy a harness step may carry: which outcomes trigger a re-run, how many times, and after
// how many failures the run escalates instead of repeating itself.
#Redo: {on_fail?: [...#Name], max?: #Count, escalate_after?: #Count}

// D-VERB-5, D-VERB-1: one step alternative per intent (`_intent`): `run` carries its `command` and
// `guard`; a check carries exactly one verb; the harness intents carry no verb. The loader selects
// the alternative by the intent key (D-LOAD-5).
#StepAlt: {
	run:           or([#RunCommand, #RunRender]) // D-VERB-7: an install action has no phase
	check:         {#CheckFields..., #Verb...}
	harness_check: {harness_check!: #Text, #HarnessStepFields..., #DeploymentPhase...}
	harness_run:   {harness_run!: #Text, #HarnessStepFields...}
} @go(-)

#Step: or([for _, a in #StepAlt {a}]) @go(-)

// ── the OCI label contract (§16.6) ────────────────────────────────────────────
// D-CANDY-8: an artifact carries one label per concern: each field below is the label
// `ai.opencharly.<field>`, and its value is the JSON encoding of that concern's authoring definition,
// so the contract restates no shape (D-SCH-1).
// D-CANDY-9: a label step is a check, never an install step.
#LabelStepAlt: {
	check:         #StepAlt.check
	harness_check: #StepAlt.harness_check
} @go(-)

#LabelStep: or([for _, a in #LabelStepAlt {a}]) @go(-)

// One entry of `step` in a box's and a deployment's resolved value: a check of the stack and the node
// that wrote it (D-DEP-10).
#ResolvedCheck: {node!: #Ref, step!: #LabelStep}

// The declared mount points the artifact carries, read from labels alone (D-CANDY-4).
#LabelMount: {name!: #Name, path!: #GuestPath, lease?: or(_leaseModeWord), writable?: bool}
// A skill the stack's composed chain carries: `name` is the `skill:` node's key, its identity in the
// project, and the rest is that node's `#Skill` value.
#LabelSkill: {name!: #Name, #SkillFields...} @go(LabelSkillSpec)
// #Labels — the artifact's OCI label contract (§16.6): one label per concern, `ai.opencharly.<field>`,
// each the JSON encoding of that concern's authoring definition.
#Labels: {
	box!:     #Ref            // the box's identity (D-NEST-4)
	rev?:     #Rev            // the rev of the project it is built from, when it has one (D-REF-9)
	tag?:     #RepositoryTag  // the tag that reaches that rev, when one does
	os!:      #Ref            // the `os` node its content was resolved against (§16.4)
	service?: {[#Name]: #Service}
	need?:    #Need
	use?:     #Use
	provide?: #Provide
	step?:    [...#LabelStep]
	mount?:   [...#LabelMount]
	alias?:   {[#Name]: #Alias}
	skill?:   [...#LabelSkill] @go(Skill,type=[]LabelSkillSpec)
}

// D-DEP-8: a deployment's checks observe the deployment.
#DeploymentStepAlt: {
	run:           #StepAlt.run
	check:         {#StepAlt.check..., #DeploymentPhase...}
	harness_check: #StepAlt.harness_check
	harness_run:   #StepAlt.harness_run
} @go(-)

#DeploymentStep: or([for _, a in #DeploymentStepAlt {a}]) @go(-)
