package schema

import "list"

// store.cue — the host service's stores and the state transaction (DESIGN.cue `_store`, D-PROTO-13).
// Each row here has the name, the key and the value that DESIGN.cue gives it.
//
// M8: ONE `get` and ONE `put` reach every store a plugin may use. A store is a row: the key that
// names an entry, the value it holds, whether its key is a digest core gives (`addressed`: that of the
// value, and for `artifact` what D-PROTO-22 says),
// whether a plugin writes it (`put`), and whether a plugin may `list` its keys and `delete` an entry
// (`list`, D-PROTO-20).

// #Base64 — binary data on the JSON wire (D-GEN-6).
#Base64: =~"^[A-Za-z0-9+/]*={0,2}$"

#StoreRow: {
	key!:      _
	value!:    _
	addressed: *false | true
	put:       *true | false
	list:      *false | true
	permit!: [...or(_permitWord)] // who may ask for it (D-ROLE-7)
} @go(-)
_store: [#Word]: #StoreRow
_store: {
	content: {key: #Digest, value: #Base64, addressed: true, permit: ["always"]} // the content-addressed store (§4.6)
	artifact: {key: #Digest, value: #Directory, addressed: true, permit: ["always"]} // D-PROTO-22: a built image or disk, as the directory that holds it
	state:   {key: #StateKey, value: #Opaque, permit: ["own_deployment"]}                // S10: the record the calling kind's module defines (D-DEP-5)
	secret:  {key: #Name, value: #Base64, list: true, permit: ["own_deployment", "served_command"]}
	record:  {key: #Name, value: #Opaque, list: true, permit: ["always"]}                    // S10: the calling plugin's own records (D-PROTO-14)
	config:  {key: {}, value: #Opaque, put: false, permit: ["always"]}           // S10: the caller's own section, under its own schema (D-STORE-2)
	grant:   {key: #GrantKey, value: #GrantReport, put: false, permit: ["project_node"]} // D-HW-2, D-HW-3: what a node's driver grants and what it cannot
	publication: {key: #GrantKey, value: #PublicationSet, put: false, permit: ["project_node"]} // D-PUB-4: the addresses a deployment is reached at
	document: {key: {}, value: [...#DocumentReport], put: false, permit: ["always"]} // D-PROTO-17: the places of nodes and repository references
	node:     {key: #NodeKey, value: #NodeSet, put: false, permit: ["served_command"]} // D-PROTO-21: the nodes of the whole load, by kind, and their files
	command:  {key: {}, value: [...#CommandReport], put: false, permit: ["served_command"]} // D-PROTO-25: every command of the call
	release:  {key: #Repo, value: #Release, put: false, permit: ["always"]}          // D-PROTO-18: a repository's newest CalVer release
	host_path: {key: #HostPath, value: #Directory, put: false, permit: ["always"]}   // D-PROTO-24: the directory a host path stands for
	local_document: {key: {}, value: #LocalDocument, permit: ["served_command"]} // D-PROTO-19: the machine's own document, whole
	plugin_package: {key: {}, value: #PluginPackageSet, put: false, permit: ["served_command"]} // D-PROTO-23: the OS packages the plugins need on this host
} @go(-) @vocab(spec)
_storeWord: [for w, _ in _store {w}]

// #StoreKey — what `get` names: exactly one store, by its key.
#StoreKeyAlt: {for s, r in _store {(s): {(s)!: r.key}}} @go(-)
#StoreKey: or([for _, a in #StoreKeyAlt {a}]) @go(StoreKey,type=StoreKeyWire)

// #StoreValue — what `get` returns: the entry, keyed by its store.
#StoreValueAlt: {for s, r in _store {(s): {(s)!: r.value}}} @go(-)
#StoreValue: or([for _, a in #StoreValueAlt {a}]) @go(StoreValue,type=StoreValueWire)

// #PutInput — a put names its store by the value it writes, and its key unless the store is
// addressed; every put returns the digest of its value, `local_document` that of its `content` and `artifact` its key
// (D-PROTO-13, D-PROTO-19, D-PROTO-22).
#PutInputAlt: {for s, r in _store if r.put {(s): {(s)!: r.value, if !r.addressed {key!: r.key}}}} @go(-)
#PutInput: or([for _, a in #PutInputAlt {a}]) @go(PutInput,type=PutInputWire)

// #ListInput — `list` names a store and answers the names of its entries (D-PROTO-20).
_listStoreWord: [for w, r in _store if r.list {w}]
#ListInput: {store!: or(_listStoreWord)}

// #NameList — the names a `list` and an `enumerate` answer, each once.
#NameList: {name: [...#Name] & list.UniqueItems()}

// #DeleteInput — `delete` names an entry by the key a `get` names it by (D-PROTO-20).
#DeleteInputAlt: {for s, r in _store if r.list {(s): {(s)!: r.key}}} @go(-)
#DeleteInput: or([for _, a in #DeleteInputAlt {a}]) @go(DeleteInput,type=DeleteInputWire)

// #StateKey — a state entry is named by the deployment it belongs to and the record's name.
#StateKey: {identity!: #Ref, name!: #Name}

// #LocalDocument — the local document and the digest of the content a `get` found, which the `put`
// made from that `get` carries back (D-PROTO-19).
#LocalDocument: {content!: #Base64, read!: #Digest}

// #PluginPackageSet — what each plugin needs of the host, by the plugin's repository; an empty list where it needs
// nothing (D-PROTO-23).
#PluginPackageSet: {[#Repo]: #PluginPackage}
#PluginPackage: {package!: [...#OsPackage] & list.UniqueItems()}

// #PutOutput — every put returns the digest of the value it wrote, `local_document` that of its `content` and
// `artifact` its key.
#PutOutput: {digest!: #Digest}

// #CommitInput — the transaction `put` cannot be: a deployment's records replaced together,
// guarded by the revision the caller read (D-DEP-4, D-DEP-5).
#CommitInput: {identity!: #Ref, revision!: #Digest, record!: [...#StateRecord]}
#StateRecord: {name!: #Name, value!: _store.state.value} // the value a `put` to the state store writes
