package schema

// lease.cue — the shapes the host `lease` method carries (§4.6, D-HW-4) and the durable lease
// record they report (D-HW-12 to D-HW-14).
//
// The method table's `lease` row (protocol/schema/schema.cue) carries these shapes as JSON, so
// core, which answers the row, the sdk executor, which asks it, and the preempt command, which
// formats the answer, share ONE typed value. The field sets and the words are the ones DESIGN.cue
// declares.

// _leaseProgress — how far a claim has progressed, written to the state root before and after
// every ownership change (D-HW-12).
_leaseProgress: {planned: {}, cleared: {}, held: {}, ending: {}} @vocab(spec)
_leaseProgressWord: [for w, _ in _leaseProgress {w}]

// _leaseOutcome — how a lease ended, when its ender knows it (D-HW-13).
_leaseOutcome: {success: {}, failure: {}} @vocab(spec)
_leaseOutcomeWord: [for w, _ in _leaseOutcome {w}]

// #LeaseProcess — the process that last advanced a record: its id, its start time and the boot it
// started in, the three facts D-HW-14's test of a dead process reads.
#LeaseProcess: {id!: int, started!: #Text, boot!: #Text}

// #LeaseState — the durable record, one per leased resource of a claim: who claims the resource
// at which mode, which process owns the claim, how far it has progressed, and each running holder
// it means to stop, listed before any is stopped.
#LeaseState: {
	claimant!: #Name
	resource!: #Name
	mode!:     or(_leaseModeWord)
	process!:  #LeaseProcess
	progress!: or(_leaseProgressWord)
	outcome?:  or(_leaseOutcomeWord)
	holder!:   [...#Ref]
}

// #LeaseRecover — recovery (D-HW-13): the request carries nothing, core derives every record.
#LeaseRecover: {recover!: {}}

// #LeaseEndInput — the named end of one claimant (D-HW-14).
#LeaseEndInput: {claimant!: #Name}

// #LeaseEnd — the named end, the only key that holds a claimant.
#LeaseEnd: {end!: #LeaseEndInput}

// #LeaseInputAlt — one alternative per request key (S4); #LeaseInput is their union.
#LeaseInputAlt: {recover: #LeaseRecover, end: #LeaseEnd}
#LeaseInput:    or([for _, a in #LeaseInputAlt {a}])

// #LeaseOutput — the records that remain, the holders the call resumed, and every holder it
// reported without touching, left or held back, each with its reason.
#LeaseOutput: {lease: [...#LeaseReport], resumed: [...#Ref], left: [...#LeaseLeft]}

// #LeaseReport — one record and, when it is stranded, the reason core derived when reporting.
#LeaseReport: {state!: #LeaseState, stranded?: #Text}

// #LeaseLeft — one holder the call reported without touching, with the claimant whose record
// listed it and the reason.
#LeaseLeft: {claimant!: #Name, holder!: #Ref, reason!: #Text}
