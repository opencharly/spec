package schema

// state.cue — the persisted binding state (§8, §10.2, D-CAP-4, D-DEP-5).
//
// DESIGN.md §10.2 places "persisted state: deployment record, bindings, leases" in the contract
// module's state shapes, and DESIGN.cue leaves the state store's value `#Opaque` — "the record the
// calling kind's module defines" (_store.state, store.cue). This file defines the ONE record core
// writes for bindings, so a `bind` handle (#BindOutput.binding, bind.cue) is recorded as STATE and
// never in an authored file (D-CAP-4).
//
// WHERE IT LIVES. One state entry per deployment, keyed `#StateKey{identity: <deployment>, name:
// "binding"}`, written by `state_commit` (store.cue) so every binding of a realization is replaced in
// one transaction under the deployment lock (D-DEP-4). One record rather than one entry per binding
// because a binding's natural key — a capability type word (`driver_api`) and a need name
// (`OPENAI_API_KEY`) — is not a #Name, and encoding it into one would invent a second spelling.
//
// WHAT IT HOLDS. Per capability type, per need/use name: the provide the solver chose
// (`provided_by`, D-CAP-3) and the HANDLE the type's owner returned. The owner itself is not stored:
// a capability type has exactly one owner (D-CAP-2), reached through the registry as `type:<word>`,
// so `unbind` routes by the type key alone. Core never inspects `binding` (S10).

// #BindingStateName — the state record name the binding state is written under.
#BindingStateName: "binding" @go(-)

// #BindingEntry — one realized binding: the chosen provide and the owner's handle.
#BindingEntry: {
	provided_by!: #Ref
	binding!:     #Opaque // S10 — foreign-owned: only the type's owner reads it (D-CAP-2)
}

// #BindingState — a deployment's binding record: capability type → need/use name → entry.
#BindingState: {[#Word]: {[string]: #BindingEntry}}
