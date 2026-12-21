package protocol

import (
	wire "github.com/opencharly/spec/schema"
)

#RequestFields: {header!: wire.#CallHeader}

// D-ROLE-7: only a method of the caller-request table can be started by a plugin.
#CallerRequestAlt: {
	for method, request in wire.callerRequest {
		(method): {(method)!: request, #RequestFields...}
	}
}
#CallerRequest: or([for _, alt in #CallerRequestAlt {alt}])
