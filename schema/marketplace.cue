package schema

import "list"

// CUE schema for the `marketplace` KIND — the `marketplace:` node, a first-party kind word
// (DESIGN §15): a family's metadata and the MCP servers it ships to a harness.
//
// DESIGN.cue #Marketplace, @owner(doc): the shape here implements it.
#Marketplace: {
	description!: #Text
	caption!:     #Text  // D-KIND-6: the words a harness shows for the marketplace
	imprint!:     #Name  // D-KIND-6: the name its corpus is distributed under to the harnesses' installers
	keeper!:      #Text  // D-KIND-6: who answers for the corpus, its keeper (DESIGN §1)
	codebase!:    #Repo  // D-KIND-6: the repository the corpus is published in, which the harnesses' installers fetch (D-REF-3)
	homepage?:    #Url   // D-KIND-6: the page a harness links for the marketplace
	license!:     #Text  // D-KIND-6: the license the corpus is published under
	family!:      {[#Name]: #MarketplaceFamily}
	settings?:    #MarketplaceSettings
}
#MarketplaceSettings: {enabled_family?: #NameSet} // the families a harness enables, by key
// One entry of a family's `.mcp.json`: a server the harness starts, or one it reaches.
#McpCommandFields: {arg?: [...#Text], env?: {[#EnvName]: #Text}}
#McpServerAlt: {
	command: {command!: #Text, #McpCommandFields...}
	url:     {url!: #Url}
} @go(-)
#McpServer: or([for _, a in #McpServerAlt {a}]) // D-LAW-1
#MarketplaceFamily: {
	bundle!:      #Name // D-KIND-6: the family as a harness installs it: the first segment of `/<bundle>:<moniker>`
	caption?:     #Text // the words a harness shows for the family
	category:     *"development" | #SkillCategoryWord
	mcp_server?:  {[#Name]: #McpServer} // the MCP servers the family ships to a harness
	description?: #Text
	keyword?:     #TextSet
	profile?:     [...or(_profileWord)] & list.UniqueItems()
}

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
