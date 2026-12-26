package schema

// node_input.cue — the node a method of the method table is called with, and the input of a kind's
// `validate` (DESIGN.cue, Part 3, "messages shared by several methods"). The NAMES and the FIELD SETS
// are DESIGN.cue's.
//
// A method is called with one node: its identity, its body under the kind's own schema, and the
// references the node links, each already resolved (§11.1 stage 4), so a plugin reads no other node
// and no store to learn what a reference names. `resolve`, `status` and `venue` take that node as it
// is; the inputs of the methods that add to it are built on it. `validate` runs before anything is
// resolved, so its input is a shape of its own.

// #Resolved — one linked reference, as the linker resolved it: the kind of the node it names, the
// digest of that node's resolved value, and the value. S10: the value is the referenced kind's own
// schema, which the contract does not know.
#Resolved: {kind!: #Word, digest!: #Digest, value!: #Opaque} // S10: the referenced kind's own value

// #NodeInput — the node a method is called with: the input of `resolve`, `status` and `venue`, and the base of every method input that adds to it.
#NodeInput: {
	identity!:  #Ref
	body!:      #Opaque // S10: the node's body under its kind's schema
	reference!: {[#Ref]: #Resolved} // the linked references of the node (§11.1 stage 4)
}

// #ValidateInput — the input of a kind's `validate` method (DESIGN D-ROLE-8): the node, and what the
// kind's rules over the whole load need. Core derives all of it from the load. Validation runs before
// resolution, so no resolved value is in it: a reference has the name of the node it links to, and that
// node's body stands under `node`. The host row `project` is no path to a resolved value there either.
//
// It names every node by its name in the load: the identity in the node's own project, with the
// namespace of each import on the way there from the root document in front.
#ValidateInput: {
	identity!:  #Ref // its name in the load
	body!:      #Opaque // S10: the node's body under its kind's schema
	reference!: {[#Ref]: #Ref} // each node reference as the body writes it, and the name in the load of the node it links to
	repo_root!: #Directory // the repository root of the document that defines the node
	node!:      {[#Ref]: #KindNode} // every other node of the load, whichever plugin serves its kind, by its name in the load
	stack!:     {[#Ref]: [...#Ref]} // every stack of the load, and the candies it composes, by the same names
} @owner(core)

#KindNodeFields: {
	identity!:       #Ref // in its own project: its foreign names derive from it (D-NEST-4)
	kind!:           #Word // the word of its registry key: `candy` for a candy or box
	body!:           #Opaque // S10: as validation sees it, linked and with the defaults applied (D-DEF-3)
	reference!:      {[#Ref]: #Ref} // each node reference as the body writes it, and the name in the load of the node it links to
	image_registry?: #ImageRegistry // the effective one of that document, absent where there is none (D-CANDY-10)
} @go(-) @owner(core)
// #KindNode — a node as another node's rule sees it (DESIGN D-ROLE-8). A rule compares names and never
// resolves a reference itself: `reference` has the name in the load of the node each one links to.
// It never has the node's directory: a rule opens only files of its own node (D-PROTO-13).
// S10: the body is the schema of the node's own kind, which the contract does not know.
#KindNode: {#KindNodeFields...} @owner(core)

// #ResolveOutput — what a kind method returns: the node's resolved value and its digest. S10: the
// value is the node's own schema, which the contract does not know.
#ResolveOutput: {value!: #Opaque, digest!: #Digest} // S10: the node's own resolved value
