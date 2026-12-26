package schema

// #Directory — a directory of the host, or of the venue a volume is realized in (D-VOL-8): a literal
// absolute path, any `$` in it a character of its name. #AbsPath is what an author writes (D-SCH-7).
#Directory: =~"^/" @owner(core)

// #RunInput — the input of a subcommand's `run` method (D-PROTO-16): its arguments, and where the
// command was typed. The owning plugin defines the fields of `config` (S10).
#RunInput: {
	config!:    #Opaque    // S10: the arguments, in the form D-CLI-8 gives them
	directory!: #Directory // the working directory, or the one `-C` names
	repo_root?: #Directory // the root of the call's project; absent when the command runs outside one
	format: *"text" | "json" // D-CLI-4: the form of what the command prints
} @owner(core)
