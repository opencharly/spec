package schema

// secret.cue — the paths a document writes and the shapes of a secret (D-SCH-7, D-SEC-1).

// #AbsPath — an absolute path, which may name `${NAME}` variables (D-SCH-7).
#AbsPath: =~"^(/|\\$\\{[A-Z_][A-Z0-9_]*\\})([^$]|\\$\\{[A-Z_][A-Z0-9_]*\\})*$"
// #GuestPath — where a mount lands in the box (DESIGN D-SCH-7): a literal absolute path, or one
// relative to the home of the box's user (`~/`), which its os decides (`base_user`).
#GuestPath: =~"^(/|~/)[^$]*$"

// #SecretUse — a `use:` of a secret: `src` is the host file its value comes from, instead of the
// secret driver (D-SEC-1, D-STORE-13). It has no field for a value.
#SecretUse: {
	src?: #HostPath
}

// The secret subsystem's `driver` methods (D-DRV-1): the method table's `read`, `write`,
// `enumerate` and `erase` rows (schema/method_table.cue) carry these shapes between core and the
// plugin that serves the selected secret driver. The field sets are the ones DESIGN.cue declares.

// #SecretKey — what `read` and `erase` name: one secret, by its name.
#SecretKey: {name!: #Name}

// #SecretValue — what `read` returns: a secret's value, never stored or written out.
#SecretValue: {value!: #Base64}

// #SecretWrite — what `write` stores: one secret's name and its value.
#SecretWrite: {name!: #Name, value!: #Base64}

// #EnumerateInput — what `enumerate` takes: nothing, because it answers every name (D-PROTO-20).
#EnumerateInput: {}
