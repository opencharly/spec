package schema

import "list"

// error.cue — the one error a failed call ends with (DESIGN.cue #Error, D-PROTO-7).

_errorCode:     {invalid: {}, not_found: {}, unmet: {}, conflict: {}, unavailable: {}, denied: {}, cancelled: {}, deadline: {}, internal: {}} @vocab(spec)
_errorCodeWord: [for w, _ in _errorCode {w}]
#Error: {
	code!:       or(_errorCodeWord)
	message!:    #Text
	identity?:   #Ref
	position?:   #Position @go(Position,type=*Position)
	diagnostic?: [...#Diagnostic]
	request?:    #CallId
	detail?:     [...#AuditDetail] & list.MaxItems(32)
} @owner(core)
#Position: {file!: #Text, line!: #Line} @owner(core)
