package schema

// node_input.cue — the node a method of the method table is called with, and the input of a kind's
// `validate` (DESIGN.cue, Part 3, "messages shared by several methods"). The NAMES and the FIELD SETS
// are DESIGN.cue's.
//
// A method is called with one node: its identity, its body under the kind's own schema, and the
// references the node links, each already resolved (§11.1 stage 4), so a plugin reads no other node
// and no store to learn what a reference names. `resolve`, `status` and `venue` take that node as it
// is; the inputs of the methods that add to it, `validate` among them, are built on it.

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

// #ValidateInput — the input of a kind's `validate` method (DESIGN D-ROLE-8): the node as #NodeInput
// has it, and what the kind's rules over the whole load (§12.4) need. Core derives all of it from the
// load. Validation runs before resolution (§11.1), so the host row `project`, which returns a resolved
// value, is not a path to another node's value there.
#ValidateInput: {
	#NodeInput...
	repo_root!: #Directory // the repository root of the document that defines the node
	kind_node!: {[#Ref]: #KindNode} // every other node of the node's kind that the same plugin at the same rev serves
	stack!:     {[#Ref]: [...#Ref]} // every stack of the load, and the candies it composes
}

// #KindNode — a node of the validated node's kind: its body as validation sees it (§12.1 step 4) and
// the repository root of its document. S10: the body is the node's own kind's schema, which the
// contract does not know.
#KindNode: {body!: #Opaque, repo_root!: #Directory} // S10: the node's body under its kind's schema

// #ResolveOutput — what a kind method returns: the node's resolved value and its digest. S10: the
// value is the node's own schema, which the contract does not know.
#ResolveOutput: {value!: #Opaque, digest!: #Digest} // S10: the node's own resolved value
