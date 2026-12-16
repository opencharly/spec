package schema
// The stored artifact is identified by its signed form and content digest.
// The generated Go name keeps it distinct from the in-process install step's
// legacy path-bearing ArtifactRef. The CUE contract name remains unchanged.
#ArtifactRef: {form!: or(_formWord), digest!: #Digest} @owner(spec) @go(WireArtifactRef)

#BuildInput:     {identity!: #Ref, start!: #ArtifactRef @go(Start,type=WireArtifactRef), ir!: [...#Action], form!: or(_formWord)} @owner(core)
#BuildOutput:    {artifact!: #ArtifactRef @go(Artifact,type=WireArtifactRef)} @owner(core)
