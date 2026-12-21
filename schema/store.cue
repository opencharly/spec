package schema

// store.cue — the host service's stores and the state transaction (§4.6, M8), PORTED from
// DESIGN.cue, not re-designed.
//
// DESIGN.cue declares the store table, its key/value alternatives, the state key and the state
// transaction at :1415-1454. This file is that declaration moved into the contract module so the
// types can be generated from it. The NAMES, the ROWS and the FIELD SETS are DESIGN.cue's.
//
// WHY IT EXISTS NOW. D-DEP-5: realized state — resolved ports and images, BINDINGS, leases, reverse
// records, the kind's own records — "lives in the state root (§20), written through `put` with a
// `state` key". D-CAP-4 makes a binding exactly such state. Until these shapes cross the wire, a
// `bind` handle (#BindOutput.binding, bind.cue) has nowhere to be recorded, which is the second
// question of opencharly/spec#370.
//
// M8: ONE `get` and ONE `put` reach every store a plugin may use. A store is a row: the key that
// names an entry, the value it holds, whether its key is the digest of its value (`addressed`), and
// whether a plugin writes it (`put`).

// #Base64 — binary data on the JSON wire (D-GEN-6). DESIGN.cue:67, byte for byte.
#Base64: =~"^[A-Za-z0-9+/]*={0,2}$"

#StoreRow: {
	key!:      _
	value!:    _
	addressed: *false | true
	put:       *true | false
} @go(-)
_store: [#Word]: #StoreRow
_store: {
	content: {key: #Digest, value: #Base64, addressed: true} // the content-addressed store (§4.6)
	state:   {key: #StateKey, value: #Opaque}                // S10: the record the calling kind's module defines (D-DEP-5)
	secret:  {key: #Name, value: #Base64}
	record:  {key: #Name, value: #Opaque}                    // S10: the calling plugin's own records (D-PROTO-14)
	config:  {key: {}, value: #Opaque, put: false}           // S10: the caller's own section, under its own schema (D-STORE-2)
} @go(-) @vocab(spec)
_storeWord: [for w, _ in _store {w}]

// #StoreKey — what `get` names: exactly one store, by its key. DESIGN.cue:1425-1426.
#StoreKeyAlt: {for s, r in _store {(s): {(s)!: r.key}}} @go(-)
#StoreKey:    or([for _, a in #StoreKeyAlt {a}])        @go(StoreKey,type=StoreKeyWire)

// #StoreValue — what `get` returns: the entry, keyed by its store. DESIGN.cue:1427-1428.
#StoreValueAlt: {for s, r in _store {(s): {(s)!: r.value}}} @go(-)
#StoreValue:    or([for _, a in #StoreValueAlt {a}])        @go(StoreValue,type=StoreValueWire)

// #PutInput — a put names its store by the value it writes, and its key unless the store is
// addressed; every put returns the digest of its value. DESIGN.cue:1429-1432 (D-PROTO-13).
#PutInputAlt: {for s, r in _store if r.put {(s): {(s)!: r.value, if !r.addressed {key!: r.key}}}} @go(-)
#PutInput:    or([for _, a in #PutInputAlt {a}])                                                  @go(PutInput,type=PutInputWire)

// #StateKey — a state entry is named by the deployment it belongs to and the record's name.
// DESIGN.cue:1433.
#StateKey: {identity!: #Ref, name!: #Name}

// #PutOutput — every put returns the digest of the value it wrote. DESIGN.cue:1447.
#PutOutput: {digest!: #Digest}

// #CommitInput — the transaction `put` cannot be: a deployment's records replaced together,
// guarded by the revision the caller read (D-DEP-4, D-DEP-5).
#CommitInput: {identity!: #Ref, revision!: #Digest, record!: [...#StateRecord]}
#StateRecord: {name!: #Name, value!: _store.state.value} // the value a `put` to the state store writes
