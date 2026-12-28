package schema

import "list"

// load_node.cue — what the `node` store holds (DESIGN.cue #NodeSet, D-PROTO-21).

// D-PROTO-21: the nodes of the asked kinds, by their name in the load; `file` has each file of its repository that a
// node names, by its path below that repository's root, and the digest its content has in the store.
#NodeKey: {kind!: [#Word, ...#Word] & list.UniqueItems()} @owner(core)
#NodeSet: {[#Ref]: #LoadNode}                             @owner(core)
#LoadNode: {
	#KindNodeFields...
	file!: {[#RelPath]: #Digest}
	repo!: #Repo // the repository of its project
	rev?:  #Rev  // the rev its project was reached at; none for the call's project, one reached by a path, and an override (D-REF-9)
} @owner(core)
