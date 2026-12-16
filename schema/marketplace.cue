package schema

import "list"

// CUE schema for the `marketplace` KIND — the `marketplace:` node, a first-party kind word
// (DESIGN §15): a family's metadata and the MCP servers it ships to a harness.
//
// DESIGN.cue #Marketplace, @owner(doc): the shape here implements it.
#Marketplace: {
	description!: #Text
	family!:      {[#Name]: #MarketplaceFamily}
	settings?:    #MarketplaceSettings
}
#MarketplaceSettings: {enabled_plugin?: #NameSet}
// One entry of a family's `.mcp.json`: the server's own launch spec.
#McpServerRow: {command?: #Text, arg?: #TextSet, env?: {[#EnvName]: #Text}, url?: #Url}
#MarketplaceFamily: {
	category:     *"development" | or(_skillCategoryWord)
	mcp_server?:  {[#Name]: #McpServerRow}
	description?: #Text
	keyword?:     #TextSet
	profile?:     [...or(_profileWord)] & list.UniqueItems()
	server?:      {[#Name]: #Server} // the MCP servers the family ships to a harness
}
#ServerAlt: {
	url:  {url!: #Url}
	argv: {argv!: [...#Text]}
}
#Server: or([for _, a in #ServerAlt {a}])

// --- vocabulary tables (S3) --------------------------------------------------
// Every closed set of words is a table keyed by word, `<x>Word` is derived from it,
// and the enum an author meets is `or(<x>Word)` — so the table and the enum cannot
// disagree and a new word is ONE row here. `@vocab` names the owner (§3.1): these
// sets are compiled into THIS contract module, so the owner is `spec`.
//
// Each table is named after its word when that name is unique in the schema, and
// `<definition><Field>` when it is not; the comment above it names its site.

// #MarketplaceFamily.profile
_profile: {developer: {}, user: {}, container: {}} @vocab(spec)
_profileWord: [for w, _ in _profile {w}]
