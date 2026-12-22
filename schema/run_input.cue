package schema

// #Directory — a directory of the host as core found it: a literal absolute path, any `$` in it a
// character of its name. #AbsPath is what an author writes (D-SCH-7).
#Directory: =~"^/" @owner(core)

// #RunInput — the input of a subcommand's `run` method (D-PROTO-16): its arguments, and where the
// command was typed. The owning plugin defines the fields of `config` (S10).
#RunInput: {
	config!:    #Opaque    // S10: the subcommand's arguments
	directory!: #Directory // the working directory, or the one `-C` names
	repo_root?: #Directory // the root of the call's project; absent when the command runs outside one
} @owner(core)
