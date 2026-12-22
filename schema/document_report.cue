package schema

// document_report.cue — what the `document` store holds (DESIGN.cue #DocumentReport, D-PROTO-17).

// D-PROTO-17: one document of the call's project. A refused document has `error` and the nodes read from it, and no
// `reference`, because only the schema says what a reference is.
#DocumentReportFields: {file!: #RelPath, node!: [...#NodePlace]} @go(-) @owner(core)
#DocumentReportAlt: {
	reference: {reference!: [...#ReferencePlace], #DocumentReportFields...}
	error:     {error!: #Error, #DocumentReportFields...}
} @go(-) @owner(core)
#DocumentReport:       or([for _, a in #DocumentReportAlt {a}])               @go(-)              // gengotypes: hand-written DocumentReport (spec/union_types.go)
#PlaceFields:          {line!: #Line, column!: #Line}                         @go(-) @owner(core) // both count from 1
#NodePlace:            {name!: #Ref, kind?: #Word, #PlaceFields...}           @owner(core)        // `name` is the node's identity and `kind` the kind word written; a candy has none (D-KIND-1)
#ReferencePlaceFields: {repo!: #Repo, override?: #Directory, #PlaceFields...} @go(-) @owner(core) // `override` stands beside the tag or rev as written (D-REF-9)
#ReferencePlaceAlt: {
	tag: {tag!: #RepositoryTag, #ReferencePlaceFields...}
	rev: {rev!: #Rev, #ReferencePlaceFields...}
} @go(-) @owner(core)
#ReferencePlace: or([for _, a in #ReferencePlaceAlt {a}]) @go(-) // gengotypes: hand-written ReferencePlace (spec/union_types.go)
