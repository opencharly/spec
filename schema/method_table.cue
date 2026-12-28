package schema

// D-ROLE-1: the method table, one row per method: the role that serves it, its input and output,
// and whether it streams. The wire is rendered from this table, so a row cannot drift from it
// without the proto gate failing. `describe` and `shutdown` are the two control methods beside it.

// D-ROLE-2: what one method takes and returns, and whether it streams.
#CallRow: {input!: _, output!: _, stream: *false | bool}

// #MethodRow — a row of the method table (S11).
#MethodRow: {#CallRow..., role!: or(_roleWord)}

// Every method of the table.
_methodWord: [for w, _ in method {w}]

// The one method table and the caller-request table are fields other packages can read: the
// protocol package renders the wire and #CallerRequest from them.
method: [#Word]: #MethodRow
method: {
	validate:   {role: "kind", input: #ValidateInput, output: #ValidateOutput}
	resolve:    {role: "kind", input: #NodeInput, output: #ResolveOutput}
	migrate:    {role: "kind", input: #MigrateInput, output: #MigrateOutput}
	build:      {role: "kind", input: #BuildInput, output: #BuildOutput}
	realize:    {role: "driver", input: #RealizeInput, output: #RealizeOutput, stream: true}
	transition: {role: "driver", input: #TransitionInput, output: #Done}
	status:     {role: "driver", input: #NodeInput, output: #StatusOutput}
	admit:      {role: "driver", input: #AdmitInput, output: #AdmitOutput}
	activate:   {role: "driver", input: #ActivateInput, output: #Done}
	log:        {role: "driver", input: #LogInput, output: #Done, stream: true}
	copy:       {role: "driver", input: #CopyInput, output: #Done, stream: true}
	console:    {role: "driver", input: #NodeInput, output: #Done, stream: true}
	venue:      {role: "driver", input: #NodeInput, output: #VenueOutput}
	capture:    {role: "driver", input: #CaptureInput, output: #CaptureOutput, stream: true}
	restore:    {role: "driver", input: #RestoreInput, output: #Done, stream: true}
	grant:      {role: "driver", input: #GrantInput, output: #GrantOutput}
	read:       {role: "driver", input: #SecretKey, output: #SecretValue} // the secret subsystem: a secret's value
	write:      {role: "driver", input: #SecretWrite, output: #Done}
	enumerate:  {role: "driver", input: #EnumerateInput, output: #NameList} // D-PROTO-20: the names of the secrets it keeps for charly
	erase:      {role: "driver", input: #SecretKey, output: #Done}
	check:      {role: "verb", input: #CheckInput, output: #CheckOutput}
	run:        {role: "subcommand", input: #RunInput, output: #Done, stream: true} // D-PROTO-25
	bind:       {role: "type", input: #BindInput, output: #BindOutput}
	unbind:     {role: "type", input: #UnbindInput, output: #Done}
	call:       {role: "api", input: #CallInput, output: #CallOutput}
	// the rows core serves (D-PROTO-1): a plugin reaches core with them as it reaches any other plugin
	exec:    {role: "host", input: #ExecInput, output: #ExecOutput, stream: true}
	forward: {role: "host", input: #ForwardInput, output: #ForwardOutput}
	get:     {role: "host", input: #StoreKey, output: #StoreValue}
	put:     {role: "host", input: #PutInput, output: #PutOutput}
	list:    {role: "host", input: #ListInput, output: #NameList} // D-PROTO-20
	delete:  {role: "host", input: #DeleteInput, output: #Done}
	project: {role: "host", input: #ProjectInput, output: #Resolved}
	report:  {role: "host", input: #Event, output: #Done}
	commit:  {role: "host", input: #CommitInput, output: #Done}           // the transaction `put` cannot be
	step:    {role: "host", input: #StepInput, output: #StepOutput}       // D-PROTO-15: core runs a command's steps
	closure: {role: "host", input: #ClosureInput, output: #ClosureOutput} // D-PLUG-6
}

// D-ROLE-2: the request a plugin sends to start a method, per method; a method it does not name is
// never started by a plugin.
callerRequest: {
	validate:   #NodeRequest
	resolve:    #NodeRequest
	migrate:    #NodeRequest
	build:      #BuildRequest
	realize:    #NodeRequest
	transition: #TransitionRequest
	status:     #NodeRequest
	log:        #LogRequest
	copy:       #CopyRequest
	console:    #NodeRequest
	venue:      #NodeRequest
	capture:    #CaptureRequest
	restore:    #RestoreRequest
}

// _roleMethod — the methods of each role, read from the table.
_roleMethod: {for k in _roleWord {(k): [for w, r in method if r.role == k {w}]}}
