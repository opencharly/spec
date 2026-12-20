package protocol

import wire "github.com/opencharly/spec/schema"

// D-ROLE-7: only the rows with a caller shape can be started by a plugin.
#CallerRequestAlt: {
	for method, row in #MethodTable if row.caller != _|_ {
		(method): {(method)!: row.caller, header!: wire.#CallHeader}
	}
}
#CallerRequest: or([for _, alt in #CallerRequestAlt {alt}])
