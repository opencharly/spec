package protocol

import (
	"list"

	wire "github.com/opencharly/spec/schema"
)

#RequestFields: {header!: wire.#CallHeader}

// D-ROLE-7: only the rows with a caller shape can be started by a plugin.
_methodFieldWord: {for method, row in wire.#MethodTable {(method): [for field, _ in row {field}]}}
_callerMethodWord: [for method, fields in _methodFieldWord if list.Contains(fields, "caller") {method}]
#CallerRequestAlt: {
	for method in _callerMethodWord {
		(method): {(method)!: wire.#MethodTable[method].caller, #RequestFields...}
	}
}
#CallerRequest: or([for _, alt in #CallerRequestAlt {alt}])
