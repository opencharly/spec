package schema

import "list"
import "strings"

// The reserved names of DESIGN.cue #TopName: document directives and the
// union of #KindAlt / _deploymentKind. These are names the document must
// not reinterpret as user-chosen nodes; they neither activate providers
// nor change the transitional #NodeDoc reader's directive classification.
_documentDirective: {
	repo:          {keeper: false}
	plugin:        {keeper: false}
	import:        {keeper: false}
	discover:      {keeper: false}
	default:       {keeper: false}
	driver:        {keeper: true}
	resource:      {keeper: true}
	local_install: {keeper: true}
	section:       {keeper: true}
	port_range:    {keeper: true}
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
// D-DOC-2: check these keys on the authored document before defaults are filled.
#DocumentKeeperFields: [for w, r in _documentDirective if r.keeper {w}] @go(-)
_documentKindWord: [for w, _ in _documentKind {w}]
_documentReservedName: strings.Join(list.Concat([_documentDirectiveWord, _documentKindWord]), "|")

#TopName:   #Name & !~"^(\(_documentReservedName))$" & !~"^check-" // D-SCH-6, D-NAME-2
#Namespace: #TopName
#DocumentDirectivePolicy: {for w, r in _documentDirective {(w): r.keeper}} @go(-)
