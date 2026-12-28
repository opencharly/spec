package schema
// The stored artifact is identified by its signed form and content digest.
// Its Go type is WireArtifactRef, because an install step has a Go type ArtifactRef, with paths.
#ArtifactRef: {form!: or(_formWord), digest!: #Digest} @owner(spec) @go(WireArtifactRef)

#BuildInput:     {identity!: #Ref, start!: #ArtifactRef, ir!: [...#Action], form!: or(_formWord)} @owner(core)
#BuildOutput:    {artifact!: #ArtifactRef} @owner(core)
