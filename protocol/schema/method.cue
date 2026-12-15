package protocol

import "list"

// D-PROTO-1, D-ROLE-2: the one service and its messages, rendered from the method table
// (#MethodTable in schema.cue). A row cannot drift from the wire: the proto is generated from
// this file, and internal/wiregen's gate fails when the generated proto and the table differ.
//
// A request carries the call header (D-PROTO-12) and the row's input, under the row's own key
// (S4); a reply carries the row's output, or the one #Error (D-PROTO-7); a `stream` row's RPC is
// server-streaming and carries StreamFrame messages (D-PROTO-10).

#RowRequest: [for w, r in #MethodTable {{
	name: r.msg + "Input"
	doc:  "`" + w + "`: the " + r.input + " as JSON, with the call header."
	fields: [
		{name: w, type: "bytes", number: 1},
		{name: "header_json", type: "bytes", number: 2, doc: "#CallHeader as JSON"},
	]
}}]

#RowReply: [for w, r in #MethodTable {{
	name: r.msg + "Output"
	doc:  "`" + w + "`: the " + r.output + " as JSON, or the one error."
	fields: [
		{name: w, type: "bytes", number: 1},
		{name: "error_json", type: "bytes", number: 2, doc: "#Error as JSON"},
		{name: "call_id", type: "string", number: 3},
	]
}}]

#RowMessages: list.Concat([#RowRequest, #RowReply])

// #Stream carries one of the three arms (chunk, resize, exit); the service's streaming RPCs
// carry it in place of a reply.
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
		[for w, r in #MethodTable {{
			name:             w
			request:          r.msg + "Input"
			response:         r.msg + "Output"
			client_streaming: r.stream || false
			server_streaming: r.stream || false
		}}],
		[
			{name: "describe", request: "Empty", response: "Capabilities", doc: "the plugin's capabilities, read once on connect"},
			{name: "shutdown", request: "Empty", response: "Empty", doc: "stop the plugin at the end of the invocation"},
		],
	])
}
