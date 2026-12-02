package spec

// store_types.go — the Go shapes of the host service's keyed alternatives (schema/store.cue).
//
// #StoreKey, #StoreValue and #PutInput are each a CUE disjunction of one-key structs
// (`{content!: …} | {state!: …} | …`). `cue exp gengotypes` degrades a disjunction to `any`
// (union_types.go's preamble), so each gets ONE hand-written struct here with one optional field per
// store row, named by the generated @go(…,type=…) of its def. Which ONE field is set is the CUE
// def's job: the JSON a plugin sends is validated against #StoreKey / #StoreValue / #PutInput, which
// admit exactly one store per message. These structs only carry what the schema already decided.
//
// The field set is the `_store` table's row set (content, state, secret, config). A row added to
// the table without a field here is caught by TestStoreWireCoversEveryStore.

// StoreKeyWire is the Go shape of #StoreKey: the `get` input, naming one store by its key.
type StoreKeyWire struct {
	Content Digest    `yaml:"content,omitempty" json:"content,omitempty"`
	State   *StateKey `yaml:"state,omitempty" json:"state,omitempty"`
	Secret  Name      `yaml:"secret,omitempty" json:"secret,omitempty"`
	// Config is the caller's own configuration section; its key is the empty struct (DESIGN.cue:1423),
	// so presence is the whole key.
	Config *struct{} `yaml:"config,omitempty" json:"config,omitempty"`
}

// StoreValueWire is the Go shape of #StoreValue: the `get` output, the entry keyed by its store.
type StoreValueWire struct {
	Content Base64 `yaml:"content,omitempty" json:"content,omitempty"`
	State   Opaque `yaml:"state,omitempty" json:"state,omitempty"`
	Secret  Base64 `yaml:"secret,omitempty" json:"secret,omitempty"`
	Config  Opaque `yaml:"config,omitempty" json:"config,omitempty"`
}

// PutInputWire is the Go shape of #PutInput: a put names its store by the value it writes, and
// carries the key unless the store is content-addressed. `config` has no arm: a plugin never writes
// it (`put: false`, D-STORE-2).
type PutInputWire struct {
	Content Base64 `yaml:"content,omitempty" json:"content,omitempty"`
	State   Opaque `yaml:"state,omitempty" json:"state,omitempty"`
	Secret  Base64 `yaml:"secret,omitempty" json:"secret,omitempty"`
	// Key is the entry's key for a non-addressed store: a #StateKey for `state`, a #Name for
	// `secret`. It is raw JSON because its shape is chosen by which value arm is set.
	Key PutKey `yaml:"key,omitempty" json:"key,omitempty"`
}

// PutKey is the key of a non-addressed put: a #StateKey (object) or a #Name (string).
type PutKey = any
