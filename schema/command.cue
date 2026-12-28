package schema

import "list"

// D-PROTO-8: the deadline of a command, in its definition (#CommandRow); never an argument of the call.
#CommandDeadline: {deadline!: #Duration & !~"^0+(ms|s|m|h)$"} @owner(spec)

// D-CLI-8: what a command plugin defines for its word: the one command it is, or its subcommands.
#CommandAlt:   {row: #CommandRow, table: #CommandTable} @owner(spec) @go(-)
#Command:      or([for _, a in #CommandAlt {a}])
#CommandTable: {[#CommandPath]: #CommandRow} @owner(spec)
#CommandPath:  =~"^[a-z][a-z0-9-]*( [a-z][a-z0-9-]*)*$" @owner(spec) // the words typed after the command word
#CommandRow: {
	#CommandDeadline...
	mutates:     *false | bool
	interactive: *false | bool // gets each key of its terminal as typed
	argument!:   #Opaque // S10: a closed definition of the plugin, with a field for each argument
	place?:      [_, ...] & [...#ArgumentName] & list.UniqueItems() // the arguments typed by place, in this order
	rest?:       #ArgumentName // the list that takes every word after those, as typed
} @owner(spec)
#ArgumentName: =~"^[a-z][a-z0-9]*(_[a-z0-9]+)*$" @owner(spec)
// D-PROTO-25: one command of the call, as the store `command` reports it.
#CommandReport: {
	word!:        #KeyWord
	namespace?:   #Name
	path?:        #CommandPath
	summary!:     #Text // of the word
	description!: #Text // of this command
	argument!:    #Opaque // S10: the JSON Schema core derives from the definition
	place?:       [...#ArgumentName]
	rest?:        #ArgumentName
	deadline!:    #Duration
	mutates!:     bool
} @owner(core)
