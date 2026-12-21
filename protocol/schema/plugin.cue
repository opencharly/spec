// Authoritative CUE source for Charly's gRPC transport contract.
// proto/plugin.proto and its language bindings are generated artifacts.
package protocol

import "list"

protocol: {
	"syntax":     "proto3"
	"package":    "charlyplugin"
	"go_package": "github.com/opencharly/spec/proto"
	"doc": """
		The Charly plugin gRPC contract. One Provider service mirrors the unified
		provider interface; typed protobuf messages carry transport, streaming,
		and handshake control while CUE-generated JSON payloads carry domain data.
		"""
	"messages": list.Concat([[
		{
			"name": "Empty"
		},
	], #RowMessages, [#DescribeReply, #StreamMessage]])
	"services": list.Concat([[], [#Charly]])
}
