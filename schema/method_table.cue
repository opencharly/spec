package schema

import "list"

// D-ROLE-1: the method table, one row per method: the role that serves it, its input and output,
// and whether it streams. The wire is rendered from this table, so a row cannot drift from it
// without the proto gate failing. `describe` and `shutdown` are the two control methods beside it.

// D-ROLE-2: what one method takes and returns, and whether it streams.
#CallRow: {input!: _, output!: _, stream: *false | bool}

// D-ROLE-7: who may ask core for a row; a row with several words takes any of them.
_permit: {always: {}, project_node: {}, own_deployment: {}, served_command: {}} @vocab(spec)
_permitWord: [for w, _ in _permit {w}]

// #MethodRow — a row of the method table (S11). A row that states no permission core alone calls;
// `get`, `put`, `list` and `delete` have theirs in the row of the store they name.
#MethodRow: {#CallRow..., role!: or(_roleWord), permit: [...or(_permitWord)]}

// Every method of the table.
_methodWord: [for w, _ in method {w}]

// #ServedRow — the rows a command's candy lists under `host`: the methods and the stores that permit
// `served_command`.
_servedMethodWord: [for w, r in method if list.Contains(r.permit, "served_command") {w}]
_servedStoreWord: [for w, r in _store if list.Contains(r.permit, "served_command") {w}]
#ServedRowAlt: {method: or(_servedMethodWord), store: or(_servedStoreWord)} @go(-)
#ServedRow: or([for _, a in #ServedRowAlt {a}]) @go(-)

// The one method table and the caller-request table are fields other packages can read: the
// protocol package renders the wire and #CallerRequest from them.
method: [#Word]: #MethodRow
method: {
	validate:   {role: "kind", input: #ValidateInput, output: #ValidateOutput, permit: ["project_node"]}
	resolve:    {role: "kind", input: #NodeInput, output: #ResolveOutput, permit: ["project_node"]}
	migrate:    {role: "kind", input: #MigrateInput, output: #MigrateOutput, permit: ["served_command"]}
	build:      {role: "kind", input: #BuildInput, output: #BuildOutput, permit: ["served_command"]}
	realize:    {role: "driver", input: #RealizeInput, output: #RealizeOutput, stream: true, permit: ["served_command"]}
	transition: {role: "driver", input: #TransitionInput, output: #Done, permit: ["served_command"]}
	status:     {role: "driver", input: #NodeInput, output: #StatusOutput, permit: ["project_node"]}
	admit:      {role: "driver", input: #AdmitInput, output: #AdmitOutput}
	activate:   {role: "driver", input: #ActivateInput, output: #Done}
	log:        {role: "driver", input: #LogInput, output: #Done, stream: true, permit: ["project_node"]}
	copy:       {role: "driver", input: #CopyInput, output: #Done, stream: true, permit: ["served_command"]}
	console:    {role: "driver", input: #NodeInput, output: #Done, stream: true, permit: ["served_command"]}
	venue:      {role: "driver", input: #NodeInput, output: #VenueOutput, permit: ["project_node"]}
	capture:    {role: "driver", input: #CaptureInput, output: #CaptureOutput, stream: true, permit: ["served_command"]}
	restore:    {role: "driver", input: #RestoreInput, output: #Done, stream: true, permit: ["served_command"]}
	grant:      {role: "driver", input: #GrantInput, output: #GrantOutput}
	read:       {role: "driver", input: #SecretKey, output: #SecretValue} // the secret subsystem: a secret's value
	write:      {role: "driver", input: #SecretWrite, output: #Done}
	enumerate:  {role: "driver", input: #EnumerateInput, output: #NameList} // D-PROTO-20: the names of the secrets it keeps for charly
	erase:      {role: "driver", input: #SecretKey, output: #Done}
	check:      {role: "verb", input: #CheckInput, output: #CheckOutput}
	run:        {role: "subcommand", input: #RunInput, output: #Done, stream: true, permit: ["served_command"]} // D-PROTO-25
	bind:       {role: "type", input: #BindInput, output: #BindOutput}
	unbind:     {role: "type", input: #UnbindInput, output: #Done}
	call:       {role: "api", input: #CallInput, output: #CallOutput}
	// the rows core serves (D-PROTO-1): a plugin reaches core with them as it reaches any other plugin
	exec:    {role: "host", input: #ExecInput, output: #ExecOutput, stream: true, permit: ["own_deployment", "served_command"]}
	forward: {role: "host", input: #ForwardInput, output: #ForwardOutput, permit: ["own_deployment", "served_command"]}
	get:     {role: "host", input: #StoreKey, output: #StoreValue}
	put:     {role: "host", input: #PutInput, output: #PutOutput}
	list:    {role: "host", input: #ListInput, output: #NameList} // D-PROTO-20
	delete:  {role: "host", input: #DeleteInput, output: #Done}
	project: {role: "host", input: #ProjectInput, output: #Resolved, permit: ["project_node"]}
	report:  {role: "host", input: #Event, output: #Done, permit: ["always"]}
	commit:  {role: "host", input: #CommitInput, output: #Done, permit: ["own_deployment"]}           // the transaction `put` cannot be
	audit:   {role: "host", input: #AuditInput, output: #Done, permit: ["always"]}
	step:    {role: "host", input: #StepInput, output: #StepOutput, permit: ["served_command"]}       // D-PROTO-15: core runs a command's steps
	closure: {role: "host", input: #ClosureInput, output: #ClosureOutput, permit: ["always"]} // D-PLUG-6
	lease:   {role: "host", input: #LeaseInput, output: #LeaseOutput, permit: ["served_command"]}     // D-HW-4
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
