package schema

// node_input.cue — what every kind method of the method table takes (DESIGN.cue, Part 3, "messages
// shared by several methods"). The NAMES and the FIELD SETS are DESIGN.cue's.
//
// A kind method is called with one node: its identity, its body under the kind's own schema, and
// the references the node links, each already resolved (§11.1 stage 4), so a plugin reads no other
// node and no store to learn what a reference names.

// #Resolved — one linked reference, as the linker resolved it: the kind of the node it names, the
// digest of that node's resolved value, and the value. S10: the value is the referenced kind's own
// schema, which the contract does not know.
#Resolved: {kind!: #Word, digest!: #Digest, value!: #Opaque} // S10: the referenced kind's own value

// #NodeInput — the input of every kind method.
#NodeInput: {
	identity!:  #Ref
	body!:      #Opaque // S10: the node's body under its kind's schema
	reference!: {[#Ref]: #Resolved} // the linked references of the node (§11.1 stage 4)
}

// #ResolveOutput — what a kind method returns: the node's resolved value and its digest. S10: the
// value is the node's own schema, which the contract does not know.
#ResolveOutput: {value!: #Opaque, digest!: #Digest} // S10: the node's own resolved value
