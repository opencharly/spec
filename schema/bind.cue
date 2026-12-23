package schema

// The inputs and outputs of `bind` and `unbind`, which the owner of a capability type serves (D-CAP-4). A
// binding is state and never authored. `spec/needsolver` decides which provide a need is bound to (D-CAP-3).

// #BindNeed — the entry under `need:` or `use:`.
#BindNeed: {
	type!:   #Word
	name!:   #Text
	config!: #Opaque // S10 — foreign-owned: only its type knows the shape (D-CAP-2)
}

// #BindInput — a need or use of the node `deployment`, and what it is bound to. `provide` is absent where no
// node provides it: a use bound to its default, and a secret.
#BindInput: {
	need!:       #BindNeed
	provide?:    #BindProvide @go(Provide,optional=nillable)
	deployment!: #Ref
}

// #BindProvide — the providing node, and its entry under `provide:`.
#BindProvide: {
	node!:   #Ref
	config!: #Opaque // S10 — foreign-owned: only its type knows the shape (D-CAP-2)
}

// #BindOutput — the binding that the type's owner returns, which core records.
#BindOutput: {
	binding!: #Binding
}

// #UnbindInput — the recorded binding that ends, and its deployment.
#UnbindInput: {
	binding!:    #Binding
	deployment!: #Ref
}

// #Opaque — a value whose shape its owner decides.
#Opaque: {...} @go(Opaque,type=map[string]any)
