package schema

import "strings"

// D-ROLE-6 and D-PROTO-12: the registry key and the core-issued correlation identity.
#Key:    =~"^(\(strings.Join(_roleWord, "|"))):[a-z][a-z0-9_]*$"
#CallId: =~"^[0-9a-f]{32}$"

// The signed call budget uses one integral number and unit. Other schema durations
// have their own legacy grammar; only the call header uses this definition.
#CallDuration: =~"^[0-9]+(ms|s|m|h)$"

// D-PROTO-8 and D-PROTO-12: the JSON payload in header_json, not a second RPC.
#CallHeader: {
	call_id!:  #CallId @go(CallID)
	key!:      #Key
	project!:  #Digest
	deadline!: #CallDuration
	grace:     #CallDuration | *"10s"
} @owner(core)

// #CallFields — what every message of a call carries beside its body (D-PROTO-12).
#CallFields: {call_id!: #CallId @go(CallID)} @owner(core)
