package protocol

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
// design definitions its input and output are. The one service is rendered from this table
// (opencharly/spec#685), so a row cannot drift from the wire without the proto gate failing.
// `describe` and `shutdown` are the two control methods beside the table's rows.
#MethodTable: {
	validate:   {role: "kind", input: "#NodeInput", output: "#ValidateOutput", stream: *false | bool}
	resolve:    {role: "kind", input: "#NodeInput", output: "#ResolveOutput", stream: *false | bool}
	migrate:    {role: "kind", input: "#MigrateInput", output: "#MigrateOutput", stream: *false | bool}
	build:      {role: "kind", input: "#BuildInput", output: "#BuildOutput", stream: *false | bool}
	realize:    {role: "kind", input: "#RealizeInput", output: "#RealizeOutput", stream: true}
	transition: {role: "kind", input: "#TransitionInput", output: "#Done", stream: *false | bool}
	status:     {role: "kind", input: "#NodeInput", output: "#StatusOutput", stream: *false | bool}
	admit:      {role: "kind", input: "#AdmitInput", output: "#AdmitOutput", stream: *false | bool}
	activate:   {role: "kind", input: "#ActivateInput", output: "#Done", stream: *false | bool}
	log:        {role: "kind", input: "#LogInput", output: "#Done", stream: true}
	venue:      {role: "kind", input: "#NodeInput", output: "#VenueOutput", stream: *false | bool}
	capture:    {role: "kind", input: "#CaptureInput", output: "#CaptureOutput", stream: true}
	restore:    {role: "kind", input: "#RestoreInput", output: "#Done", stream: true}
	grant:      {role: "kind", input: "#GrantInput", output: "#GrantOutput", stream: *false | bool}
	check:      {role: "verb", input: "#CheckInput", output: "#CheckOutput", stream: *false | bool}
	run:        {role: "subcommand", input: "#RunInput", output: "#Done", stream: true}
	bind:       {role: "type", input: "#BindInput", output: "#BindOutput", stream: *false | bool}
	unbind:     {role: "type", input: "#UnbindInput", output: "#Done", stream: *false | bool}
	call:       {role: "api", input: "#CallInput", output: "#CallOutput", stream: *false | bool}
	exec:       {role: "host", input: "#ExecInput", output: "#ExecOutput", stream: true}
	get:        {role: "host", input: "#StoreKey", output: "#StoreValue", stream: *false | bool}
	put:        {role: "host", input: "#PutInput", output: "#PutOutput", stream: *false | bool}
	project:    {role: "host", input: "#ProjectInput", output: "#Resolved", stream: *false | bool}
	report:     {role: "host", input: "#Event", output: "#Done", stream: *false | bool}
	commit:     {role: "host", input: "#CommitInput", output: "#Done", stream: *false | bool}
	audit:      {role: "host", input: "#AuditInput", output: "#Done", stream: *false | bool}
}
#MethodTableWord: [for w, _ in #MethodTable {w}]
_roleMethod: {for k, _ in _role {(k): [for w, r in #MethodTable if r.role == k {w}]}}
#StreamMethodWord: [for w, r in #MethodTable if r.stream || false {w}]
_controlMethod: ["describe", "shutdown"]
_role: {kind: {}, verb: {}, subcommand: {}, type: {}, api: {}, host: {}}
