package schema

// step_method.cue — the shapes the host `step` method carries (§4.6, D-PROTO-15).
//
// The method table's `step` row (protocol/schema/schema.cue) carries these shapes as JSON, so core,
// which answers the row, and the sdk executor, which asks it, share ONE typed value. The field
// set and the outcome words are the ones DESIGN.cue declares.

// _stepOutcome — how one step of a `step` request ended.
_stepOutcome: {passed: {}, failed: {}, skipped: {}} @vocab(spec)
_stepOutcomeWord: [for w, _ in _stepOutcome {w}]

// #StepInput — a node of the call's project and the authored steps to run against it. The request
// names no venue, phase or operating system: core resolves them (D-PROTO-15).
#StepInput: {node!: #Ref, step!: [...#Step]}

// #StepOutput — one verdict per requested step, in request order.
#StepOutput: {result!: [...#StepVerdict]}

// #StepVerdict — one step's outcome: its position in the request, counted from 1, how it ended, a
// message when it did not pass, and what its verb observed.
#StepVerdict: {
	step!:     #Count
	outcome!:  or(_stepOutcomeWord)
	message?:  #Text
	observed?: #CheckOutput
}
