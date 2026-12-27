package schema

// The method inputs and outputs DESIGN.cue declares for the method table's rows (D-ROLE-2).

#RealizationFields: {#NodeInput..., artifact?: #ArtifactRef, ir?: [...#Action], parent?: #VenueOutput, driver?: #SelectedDriver, binding!: [...#Binding], volume?: {[#Name]: #VolumePlace}} // D-CAP-9: the bindings core derived, in the one input admit and realize receive; D-VOL-8: the place of each volume it mounts, by the name of the mount
#RealizeInput:      {#RealizationFields...}
#AdmitInput:        {#RealizationFields...}
#ValidateOutput:    {diagnostic: [...#Diagnostic]}
// D-SCH-5: `tag` or `rev` is what the document's entry gave, absent for a built-in plugin; `referrer` is every node that references this one.
#MigrateInput:      {identity!: #Ref, body!: #Opaque, tag?: #RepositoryTag, rev?: #Rev, referrer: [...#KindNode]} // S10
#MigrateOutput:     {body!: #Opaque, change: [...#Text], absorb: [...#Ref]} // S10; `absorb`: the referrers this body takes over, which core removes
#CallInput:         {request!: #Opaque}                                                                                                                   // S10
#CallOutput:        {reply!: #Opaque}                                                                                                                     // S10
#Event: {
	call_id!:  #CallId
	identity?: #Ref
	activity!: #Word
	message!:  #Text
	progress?: #Fraction
}
#Fraction:     number & >=0 & <=1

// D-VENUE-5: without an `identity`, `exec` and `forward` act in the venue core resolved for the `check` the request serves.
#ExecInput:     {identity?: #Ref, command!: [...#Text], run_as?: #Account}
#ExecOutput:    {exit_status!: int}
#ForwardInput:  {identity?: #Ref, host: *"127.0.0.1" | #Hostname, port!: #Port}
#ForwardOutput: {address!: #Address}

#ProjectInput: {identity!: #Ref}
#AuditInput:   {event!: #AuditEvent}

// D-CAP-9: what one binding of each bound capability type carries, and whether a driver applies it.
#BoundRow:      {applied: *false | bool, bound!: _}
#BoundTable:    {[or(_capabilityWord)]: #BoundRow} // a row of a type that is no capability word is an error
_bound:         #BoundTable
_bound:         {env: {applied: true, bound: #BoundEnv}, secret: {applied: true, bound: {}}, endpoint: {bound: #Endpoint}, network: {applied: true, bound: {}}, harness: {bound: {}}}
#BoundEnv:      {value!: #InitNeutral}
_appliedWord:   [for w, r in _bound if r.applied {w}]
#Binding:       or([for _, a in #BindingAlt {a}])
#BindingAlt:    {for t, r in _bound {(t): {(t)!: r.bound, #BindingFields...}}}
#BindingFields: {name!: #Text}
