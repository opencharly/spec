package protocol

import "list"

// D-PROTO-1, D-ROLE-2: the one service and its messages, rendered from the method table
// (#MethodTable in schema.cue). A row cannot drift from the wire: the proto is generated from
// this file, and internal/wiregen's gate fails when the generated proto and the table differ.
//
// A request carries the call header (D-PROTO-12) and the row's input, under the row's own key
// (S4); a reply carries the row's output, or the one #Error (D-PROTO-7); a `stream` row's RPC is
// server-streaming and carries StreamFrame messages (D-PROTO-10).

#RowRequest: [for w, r in #MethodTable if w != "run" && w != "exec" {{
	name: r.msg + "Input"
	doc:  "`" + w + "`: the " + r.input + " as JSON, with the call header."
	fields: [
		{name: w, type: "bytes", number: 1},
		{name: "header_json", type: "bytes", number: 2, doc: "#CallHeader as JSON"},
	]
}}]

#RowReply: [for w, r in #MethodTable if w != "run" && w != "exec" && !(r.stream || false) {{
	name: r.msg + "Output"
	doc:  "`" + w + "`: the " + r.output + " as JSON, or the one error."
	fields: [
		{name: w, type: "bytes", number: 1},
		{name: "error_json", type: "bytes", number: 2, doc: "#Error as JSON"},
		{name: "call_id", type: "string", number: 3},
	]
}}]

// The reply of `describe`, a control method: the plugin's #DescribeOutput as JSON (D-PROTO-6),
// or the one error. It carries no call id, because describe is no call of a project (D-PROTO-8).
#DescribeReply: {
	name: "DescribeOutput"
	doc:  "`describe`: the #DescribeOutput as JSON — the module, the optional release, the source, schema and manifest digests and the methods per key — or the one error."
	fields: [
		{name: "describe", type: "bytes", number: 1},
		{name: "error_json", type: "bytes", number: 2, doc: "#Error as JSON"},
	]
}

#RowMessages: list.Concat([#RowRequest, #RowReply, [#TerminalFrame]])

// A terminal row (DESIGN §4: `run` and `exec` are bidirectional terminals) carries the call in
// ONE frame type: the first client message holds the row's input, every later one a #Stream arm
// (chunk, resize, exit). The keeper chose this shape over losing stdin or adding an arm to #Stream.
#TerminalFrame: {
	name: "TerminalFrame"
	doc:  "A terminal call's frame: the row's input (first client message), or a #Stream arm."
	fields: [
		{name: "input_json", type: "bytes", number: 1, doc: "the row's input, as JSON; set on the first client message"},
		{name: "header_json", type: "bytes", number: 4, doc: "the #CallHeader as JSON, on the first client message (D-PROTO-12)"},
		{name: "stream_json", type: "bytes", number: 2, doc: "one #Stream arm, as JSON"},
		{name: "call_id", type: "string", number: 3},
	]
}

// #Stream carries one of the three arms (chunk, resize, exit); the other streaming rows, which
// stream output only, carry it in place of a row output.
#StreamMessage: {
	name: "StreamFrame"
	doc:  "One #Stream arm: a chunk (stdin/stdout/stderr), a resize, or an exit."
	fields: [
		{name: "stream_json", type: "bytes", number: 1},
		{name: "call_id", type: "string", number: 2},
	]
}

// The one service (D-PROTO-1): one RPC per row of the table, named after the row, plus the two
// control methods.
#Charly: {
	name: "Charly"
	doc:  "The one plugin service (D-PROTO-1). A plugin answers the rows of the roles it provides; core answers the host rows and relays every other request to its key's owner."
	methods: list.Concat([
		[for w, r in #MethodTable if w != "run" && w != "exec" && !(r.stream || false) {{
			name:     w
			request:  r.msg + "Input"
			response: r.msg + "Output"
		}}],
		[for w, r in #MethodTable if w != "run" && w != "exec" && (r.stream || false) {{
			name:             w
			request:          r.msg + "Input"
			response:         "StreamFrame"
			server_streaming: true
		}}],
		[for w, _ in #MethodTable if w == "run" || w == "exec" {{
			name:             w
			request:          "TerminalFrame"
			response:         "TerminalFrame"
			client_streaming: true
			server_streaming: true
		}}],
		[
			{name: "describe", request: "Empty", response: "DescribeOutput", doc: "the plugin's identity and methods, read once on connect (§4.4): its module, release, source, schema and manifest digests and the methods it implements per key"},
			{name: "shutdown", request: "Empty", response: "Empty", doc: "stop the plugin at the end of the invocation: core calls it once, after the last call it serves, and a plugin that is not called this way ends with core"},
		],
	])
}
