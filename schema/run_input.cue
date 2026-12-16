package schema

// #RunInput — the configuration of a subcommand's existing run method (§4.2).
// The owning plugin defines the configuration fields (S10).
#RunInput: {config!: #Opaque} @owner(core) // S10
