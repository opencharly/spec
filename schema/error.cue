package schema

import "list"

// error.cue — the one error a failed call ends with (DESIGN.cue #Error, D-PROTO-7).

_errorCode:     {invalid: {}, not_found: {}, unmet: {}, conflict: {}, unavailable: {}, cancelled: {}, deadline: {}, internal: {}} @vocab(spec)
_errorCodeWord: [for w, _ in _errorCode {w}]
#Error: {
	code!:       or(_errorCodeWord)
	message!:    #Text
	identity?:   #Ref
	position?:   #Position @go(Position,type=*Position)
	diagnostic?: [...#Diagnostic]
	request?:    #CallId
	detail?:     [...#ErrorDetail] & list.MaxItems(32)
} @owner(core)
// #ErrorDetail — one structured item of context. Its value is never there, only the marker that it was (D-SEC-1).
_detailCode: {reason: {}, path: {}, field: {}, ref: {}, count: {}, duration: {}} @go(-) @vocab(spec)
_detailCodeWord: [for w, _ in _detailCode {w}]
#ErrorDetail: {
	code!:  or(_detailCodeWord)
	text!:  #Text
	value?: #Redacted @go(Value,type=*Redacted)
} @owner(core)
#Redacted: {redacted!: true} @owner(core)
#Position: {file!: #Text, line!: #Line} @owner(core)
