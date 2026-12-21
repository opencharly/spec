package schema

import "list"

// describe_method.cue — the shape the `describe` control method answers (§4.4, D-PROTO-5).
//
// The reply names the plugin's module and the methods it serves per key (D-PROTO-5). Nothing in it
// compares a version, digest or stamp (D-SCH-5). The method table (protocol/schema) tightens
// `method` to the methods of each key's role.

// _pluginRoleWord — the roles a plugin serves: every role but the core's own.
_pluginRoleWord: [for w, r in _role if !r.core {w}]

// pluginRoleWords exports the plugin roles to the protocol renderer.
pluginRoleWords: _pluginRoleWord

// #KeyWord — the word of one key of a role, the part of a registry key after its role.
#KeyWord: =~"^[a-z][a-z0-9_]*$"

// #DescribeOutput — what a plugin tells core about itself at the handshake.
#DescribeOutput: {
	module!: #Module
	// per plugin role, per word of that role: the methods served, each listed once
	method!: {for _, w in _pluginRoleWord {(w)?: {[#KeyWord]: [...#Word] & list.UniqueItems()}}}
}
