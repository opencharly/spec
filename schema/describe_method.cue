package schema

import "list"

// describe_method.cue — the shape the `describe` control method answers (§4.4, D-PROTO-5).
//
// The reply is the plugin's identity and what it implements: its module, its release (absent under
// a repository override, D-REF-9), the digests of its source, its schema and its manifest, and the
// methods it serves per key. Core compares them to its resolved inputs before it admits the plugin.
// The method table (protocol/schema) tightens `method` to the methods of each key's role.

// _pluginRoleWord — the roles a plugin serves: every role but the core's own.
_pluginRoleWord: [for w, r in _role if !r.core {w}]

// pluginRoleWords exports the plugin roles to the protocol renderer.
pluginRoleWords: _pluginRoleWord

// #KeyWord — the word of one key of a role, the part of a registry key after its role.
#KeyWord: =~"^[a-z][a-z0-9_]*$"

// #DescribeOutput — what a plugin tells core about itself at the handshake.
#DescribeOutput: {
	module!:          #Module
	release?:         #Release
	source_digest!:   #Digest   @go(SourceDigest)
	schema_digest!:   #Digest   @go(SchemaDigest)
	manifest_digest!: #Digest @go(ManifestDigest)
	// per plugin role, per word of that role: the methods served, each listed once
	method!: {for _, w in _pluginRoleWord {(w)?: {[#KeyWord]: [...#Word] & list.UniqueItems()}}}
}
