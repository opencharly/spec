package schema

// D-PROTO-1: the method table, one row per method: the role that serves it and the
// design definitions its input and output are. The one service is rendered from this table, so a
// row cannot drift from the wire without the proto gate failing.
// `describe` and `shutdown` are the two control methods beside the table's rows.

// D-ROLE-2: what one method takes and returns, and whether it streams.
#CallRow: {input!: _, output!: _, stream: *false | bool}

// #MethodRow — a row of the method table (S11): its role, the request a plugin may start it with,
// and the name its wire messages take. `input` and `output` name their definitions.
#MethodRow: {#CallRow..., role!: or(_roleWord), caller?: _, msg!: string}

// The one method table. It is a field other packages can read: the protocol package renders the
// wire from it.
methodTable: [#Word]: #MethodRow
methodTable: {
	validate: {role: "kind", caller: #NodeRequest, input: "#ValidateInput", output: "#ValidateOutput", msg: "Validate"}
	resolve: {role: "kind", caller: #NodeRequest, input: "#NodeInput", output: "#ResolveOutput", msg: "Resolve"}
	migrate: {role: "kind", caller: #NodeRequest, input: "#MigrateInput", output: "#MigrateOutput", msg: "Migrate"}
	build: {role: "kind", caller: #BuildRequest, input: "#BuildInput", output: "#BuildOutput", msg: "Build"}
	realize: {role: "driver", caller: #NodeRequest, input: "#RealizeInput", output: "#RealizeOutput", stream: true, msg: "Realize"}
	transition: {role: "driver", caller: #TransitionRequest, input: "#TransitionInput", output: "#Done", msg: "Transition"}
	status: {role: "driver", caller: #NodeRequest, input: "#NodeInput", output: "#StatusOutput", msg: "Status"}
	admit: {role: "driver", input: "#AdmitInput", output: "#AdmitOutput", msg: "Admit"}
	activate: {role: "driver", input: "#ActivateInput", output: "#Done", msg: "Activate"}
	log: {role: "driver", caller: #LogRequest, input: "#LogInput", output: "#Done", stream: true, msg: "Log"}
	venue: {role: "driver", caller: #NodeRequest, input: "#NodeInput", output: "#VenueOutput", msg: "Venue"}
	capture: {role: "driver", caller: #CaptureRequest, input: "#CaptureInput", output: "#CaptureOutput", stream: true, msg: "Capture"}
	restore: {role: "driver", caller: #RestoreRequest, input: "#RestoreInput", output: "#Done", stream: true, msg: "Restore"}
	grant: {role: "driver", input: "#GrantInput", output: "#GrantOutput", msg: "Grant"}
	read: {role: "driver", input: "#SecretKey", output: "#SecretValue", msg: "Read"}
	write: {role: "driver", input: "#SecretWrite", output: "#Done", msg: "Write"}
	check: {role: "verb", input: "#CheckInput", output: "#CheckOutput", msg: "Check"}
	run: {role: "subcommand", input: "#RunInput", output: "#Done", stream: true, msg: "Run"}
	bind: {role: "type", input: "#BindInput", output: "#BindOutput", msg: "Bind"}
	unbind: {role: "type", input: "#UnbindInput", output: "#Done", msg: "Unbind"}
	call: {role: "api", input: "#CallInput", output: "#CallOutput", msg: "Call"}
	exec: {role: "host", input: "#ExecInput", output: "#ExecOutput", stream: true, msg: "Exec"}
	get: {role: "host", input: "#StoreKey", output: "#StoreValue", msg: "Get"}
	put: {role: "host", input: "#PutInput", output: "#PutOutput", msg: "Put"}
	project: {role: "host", input: "#ProjectInput", output: "#Resolved", msg: "Project"}
	report: {role: "host", input: "#Event", output: "#Done", msg: "Report"}
	commit: {role: "host", input: "#CommitInput", output: "#Done", msg: "Commit"}
	audit: {role: "host", input: "#AuditInput", output: "#Done", msg: "Audit"}
	step: {role: "host", input: "#StepInput", output: "#StepOutput", msg: "Step"}
	closure: {role: "host", input: "#ClosureInput", output: "#ClosureOutput", msg: "Closure"}
	lease: {role: "host", input: "#LeaseInput", output: "#LeaseOutput", msg: "Lease"}
}

// _roleMethod — the methods of each role, read from the table.
_roleMethod: {for k in roleWords {(k): [for w, r in methodTable if r.role == k {w}]}}
