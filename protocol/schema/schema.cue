package protocol

import roles "github.com/opencharly/spec/schema"

#Field: {
	name:          string & !=""
	type:          string & !=""
	number:        int & >0 & <536870912
	doc?:          string
	repeated?:     bool
	optional?:     bool
	map_key_type?: string & !=""
	deprecated?:   bool
}

#Message: {
	name: string & !=""
	doc?: string
	fields?: [...#Field]
	reserved_names?: [...string]
	reserved_numbers?: [...int]
}

#Method: {
	name:              string & !=""
	request:           string & !=""
	response:          string & !=""
	doc?:              string
	client_streaming?: bool
	server_streaming?: bool
	deprecated?:       bool
}

#Service: {
	name: string & !=""
	doc?: string
	methods: [...#Method]
}

#Protocol: {
	syntax:     "proto3"
	package:    string & !=""
	go_package: string & !=""
	doc?:       string
	messages: [...#Message]
	services: [...#Service]
}

protocol: #Protocol

// D-PROTO-1: the method table of DESIGN §4. One row per method: the role that serves it and the
// design definitions its input and output are. The one service is rendered from this table, so a
// row cannot drift from the wire without the proto gate failing.
// `describe` and `shutdown` are the two control methods beside the table's rows.
#MethodTable: {
	validate: {role: "kind", caller: roles.#NodeRequest, input: "#ValidateInput", output: "#ValidateOutput", stream: *false | bool, msg: "Validate"}
	resolve: {role: "kind", caller: roles.#NodeRequest, input: "#NodeInput", output: "#ResolveOutput", stream: *false | bool, msg: "Resolve"}
	migrate: {role: "kind", caller: roles.#NodeRequest, input: "#MigrateInput", output: "#MigrateOutput", stream: *false | bool, msg: "Migrate"}
	build: {role: "kind", caller: roles.#BuildRequest, input: "#BuildInput", output: "#BuildOutput", stream: *false | bool, msg: "Build"}
	realize: {role: "driver", caller: roles.#NodeRequest, input: "#RealizeInput", output: "#RealizeOutput", stream: true, msg: "Realize"}
	transition: {role: "driver", caller: roles.#TransitionRequest, input: "#TransitionInput", output: "#Done", stream: *false | bool, msg: "Transition"}
	status: {role: "driver", caller: roles.#NodeRequest, input: "#NodeInput", output: "#StatusOutput", stream: *false | bool, msg: "Status"}
	admit: {role: "driver", input: "#AdmitInput", output: "#AdmitOutput", stream: *false | bool, msg: "Admit"}
	activate: {role: "driver", input: "#ActivateInput", output: "#Done", stream: *false | bool, msg: "Activate"}
	log: {role: "driver", caller: roles.#LogRequest, input: "#LogInput", output: "#Done", stream: true, msg: "Log"}
	venue: {role: "driver", caller: roles.#NodeRequest, input: "#NodeInput", output: "#VenueOutput", stream: *false | bool, msg: "Venue"}
	capture: {role: "driver", caller: roles.#CaptureRequest, input: "#CaptureInput", output: "#CaptureOutput", stream: true, msg: "Capture"}
	restore: {role: "driver", caller: roles.#RestoreRequest, input: "#RestoreInput", output: "#Done", stream: true, msg: "Restore"}
	grant: {role: "driver", input: "#GrantInput", output: "#GrantOutput", stream: *false | bool, msg: "Grant"}
	read: {role: "driver", input: "#SecretKey", output: "#SecretValue", stream: *false | bool, msg: "Read"}
	write: {role: "driver", input: "#SecretWrite", output: "#Done", stream: *false | bool, msg: "Write"}
	check: {role: "verb", input: "#CheckInput", output: "#CheckOutput", stream: *false | bool, msg: "Check"}
	run: {role: "subcommand", input: "#RunInput", output: "#Done", stream: true, msg: "Run"}
	bind: {role: "type", input: "#BindInput", output: "#BindOutput", stream: *false | bool, msg: "Bind"}
	unbind: {role: "type", input: "#UnbindInput", output: "#Done", stream: *false | bool, msg: "Unbind"}
	call: {role: "api", input: "#CallInput", output: "#CallOutput", stream: *false | bool, msg: "Call"}
	exec: {role: "host", input: "#ExecInput", output: "#ExecOutput", stream: true, msg: "Exec"}
	get: {role: "host", input: "#StoreKey", output: "#StoreValue", stream: *false | bool, msg: "Get"}
	put: {role: "host", input: "#PutInput", output: "#PutOutput", stream: *false | bool, msg: "Put"}
	project: {role: "host", input: "#ProjectInput", output: "#Resolved", stream: *false | bool, msg: "Project"}
	report: {role: "host", input: "#Event", output: "#Done", stream: *false | bool, msg: "Report"}
	commit: {role: "host", input: "#CommitInput", output: "#Done", stream: *false | bool, msg: "Commit"}
	audit: {role: "host", input: "#AuditInput", output: "#Done", stream: *false | bool, msg: "Audit"}
	step: {role: "host", input: "#StepInput", output: "#StepOutput", stream: *false | bool, msg: "Step"}
	closure: {role: "host", input: "#ClosureInput", output: "#ClosureOutput", stream: *false | bool, msg: "Closure"}
	lease: {role: "host", input: "#LeaseInput", output: "#LeaseOutput", stream: *false | bool, msg: "Lease"}
}
#MethodTableWord: [for w, _ in #MethodTable {w}]
_roleMethod: {for k in roles.roleWords {(k): [for w, r in #MethodTable if r.role == k {w}]}}
#StreamMethodWord: [for w, r in #MethodTable if r.stream || false {w}]
_controlMethod: ["describe", "shutdown"]
