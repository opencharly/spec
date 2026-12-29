package schema
// The stored artifact is identified by its signed form and content digest.
// Its Go type is WireArtifactRef, because an install step has a Go type ArtifactRef, with paths.
#ArtifactRef: {form!: or(_formWord), digest!: #Digest} @owner(spec) @go(WireArtifactRef)

// D-FORM-2; os, init: the values of the box's os and of the init it has for this form.
#BuildInput: {
	identity!:   #Ref
	start!:      #ArtifactRef
	ir!:         [...#Action]
	form!:       or(_formWord)
	os!:         #Opaque // S10
	init!:       #Opaque // S10
	entrypoint?: [...#Text]
	label!:      #Labels
} @owner(core)
#BuildOutput: {artifact!: #ArtifactRef} @owner(core)
