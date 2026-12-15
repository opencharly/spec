package schema

import "list"
import "strings"

// The reserved names of DESIGN.cue #TopName: document directives and the
// union of #KindAlt / _deploymentKind. These are names the document must
// not reinterpret as user-chosen nodes; they neither activate providers
// nor change the transitional #NodeDoc reader's directive classification.
_documentDirective: {
	repo:          {}
	plugin:        {}
	import:        {}
	discover:      {}
	default:       {}
	driver:        {}
	resource:      {}
	local_install: {}
	section:       {}
	port_range:    {}
} @go(-) @vocab(spec)

_documentKind: {
	source:      {}
	os:          {}
	init:        {}
	builder:     {}
	harness:     {}
	pipeline:    {}
	skill:       {}
	hook:        {}
	marketplace: {}
	doc:         {}
	pod:         {}
	vm:          {}
	kubernetes:  {}
	local:       {}
	agent:       {}
	volume:      {}
} @go(-) @vocab(spec)

_documentDirectiveWord: [for w, _ in _documentDirective {w}]
_documentKindWord: [for w, _ in _documentKind {w}]
_documentReservedName: strings.Join(list.Concat([_documentDirectiveWord, _documentKindWord]), "|")

#TopName:   #Name & !~"^(\(_documentReservedName))$" & !~"^check-" // D-SCH-6, D-NAME-2
#Namespace: #TopName
