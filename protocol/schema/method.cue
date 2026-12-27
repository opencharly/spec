package protocol

import (
	"list"
	"strings"
)
import roles "github.com/opencharly/spec/schema"

// D-PROTO-1, D-ROLE-2: the one service and its messages, rendered from the method table
// (method in the schema package). A row cannot drift from the wire: the proto is generated from
// this file, and internal/wiregen's gate fails when the generated proto and the table differ.
//
// A request carries the call header (D-PROTO-12) and the row's input, under the row's own key
// (S4); a reply carries the row's output, or the one #Error (D-PROTO-7); a `stream` row's RPC is
// server-streaming and carries StreamFrame messages (D-PROTO-10), the last of them the reply. The rows of
// #TerminalRow stream both ways.

#RowRequest: [for w, r in roles.method if !list.Contains(#TerminalRow, w) {{
	name: strings.ToTitle(w) + "Input"
	doc:  "`" + w + "`: its input as JSON, with the call header."
	fields: [
		{name: w, type: "bytes", number: 1},
		{name: "header_json", type: "bytes", number: 2, doc: "#CallHeader as JSON"},
	]
}}]

#RowReply: [for w, r in roles.method if !list.Contains(#TerminalRow, w) && !(r.stream || false) {{
	name: strings.ToTitle(w) + "Output"
	doc:  "`" + w + "`: its output as JSON."
	fields: [
		{name: w, type: "bytes", number: 1},
		{name: "error_json", type: "bytes", number: 2, doc: "#Error as JSON, of an existing plugin. A failed call ends with the status of its code (callerror)."},
		{name: "call_id", type: "string", number: 3},
	]
}}]

// The reply of `describe`, a control method: the plugin's #DescribeOutput as JSON (D-PROTO-6).
// It carries no call id: describe is no call of a project.
#DescribeReply: {
	name: "DescribeOutput"
	doc:  "`describe`: the #DescribeOutput as JSON — the module and the methods per key."
	fields: [
		{name: "describe", type: "bytes", number: 1},
		{name: "error_json", type: "bytes", number: 2, doc: "#Error as JSON, of an existing plugin. A failed call ends with the status of its code (callerror)."},
	]
}

#RowMessages: list.Concat([#RowRequest, #RowReply, [#TerminalFrame]])

// The rows whose caller sends more than the input: `run` and `console` are bidirectional terminals,
// `exec` takes the command's input, and `copy` takes the archive of an `into` (DESIGN's table of the
// streaming methods).
#TerminalRow: ["run", "exec", "copy", "console"]

// A terminal row carries the call in ONE frame type: the first client message holds the row's input,
// every later one a #Stream arm (chunk, resize, exit). The archive of a copy travels in chunks, of
// `stdin` to the plugin and of `stdout` from it; the end of the messages is its end, and an error
// instead of that end says that it is not whole. The keeper chose this shape over losing stdin or adding an arm to #Stream.
#TerminalFrame: {
	name: "TerminalFrame"
	doc:  "A terminal call's frame: the row's input (first client message), or a #Stream arm."
	fields: [
		{name: "input_json", type: "bytes", number: 1, doc: "the row's input, as JSON; set on the first client message"},
		{name: "header_json", type: "bytes", number: 4, doc: "the #CallHeader as JSON, on the first client message (D-PROTO-12)"},
		{name: "stream_json", type: "bytes", number: 2, doc: "one #Stream arm, as JSON; on the first client message of `exec` an empty chunk of `stdin`, which says that the command has an input: the chunks after it, up to the end of the client's messages"},
		{name: "call_id", type: "string", number: 3},
	]
}

// The other streaming rows stream output only: each frame carries one arm of #Stream (chunk, resize, exit),
// and the last one carries the row's output instead, for every answer is a reply (DESIGN's heading "Calls").
#StreamMessage: {
	name: "StreamFrame"
	doc:  "A streaming call's frame: one #Stream arm, or the row's output, which ends the stream."
	reserved_numbers: [2] // `call_id` in the proto this follows; reserved, so a frame that carries it there is read as before
	fields: [
		{name: "stream_json", type: "bytes", number: 1, doc: "one #Stream arm, as JSON"},
		{name: "reply_json", type: "bytes", number: 3, doc: "the row's output, as JSON; set on the last frame, alone"},
	]
}

// The one service (D-PROTO-1): one RPC per row of the table, named after the row, plus the two
// control methods.
#Charly: {
	name: "Charly"
	doc:  "The one plugin service (D-PROTO-1). A plugin answers the rows of the roles it provides; core answers the host rows and relays every other request to its key's owner."
	methods: list.Concat([
		[for w, r in roles.method if !list.Contains(#TerminalRow, w) && !(r.stream || false) {{
			name:     w
			request:  strings.ToTitle(w) + "Input"
			response: strings.ToTitle(w) + "Output"
		}}],
		[for w, r in roles.method if !list.Contains(#TerminalRow, w) && (r.stream || false) {{
			name:             w
			request:          strings.ToTitle(w) + "Input"
			response:         "StreamFrame"
			server_streaming: true
		}}],
		[for w, _ in roles.method if list.Contains(#TerminalRow, w) {{
			name:             w
			request:          "TerminalFrame"
			response:         "TerminalFrame"
			client_streaming: true
			server_streaming: true
		}}],
		[
			{name: "describe", request: "Empty", response: "DescribeOutput", doc: "the plugin's identity and methods, read once on connect (D-PROTO-5): its module and the methods it serves for every key, each a method of that key's role"},
			{name: "shutdown", request: "Empty", response: "Empty", doc: "stop the plugin at the end of the invocation: core calls it once, after the last call it serves, and a plugin that is not called this way ends with core"},
		],
	])
}
