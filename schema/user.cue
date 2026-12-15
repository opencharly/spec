package schema

// #User is a guest account declared by name in candy content. The authored
// shape supplies optional attributes; account realization belongs to the IR.
#User: {uid?: #Count, group?: #NameSet, shell?: #AbsPath}
