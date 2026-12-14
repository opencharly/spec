// Run-scoped recordings and the machine-written evidence envelope. A deployment's or a stage's
// `instrument:` names each recording by what it records (#Instrument, as DESIGN.cue writes it);
// the evidence rows of a run land in one manifest (evidence.yml).

package schema

// #Phase — the RUN-PHASE bracket enum: which check-run phase brackets an
// instrument's capture segment (build = the image/domain build steps; live =
// the check-live pass; update = the update/rebuild/re-verify step; teardown =
// the cleanup steps). DISTINCT from #Context ("build"|"deploy"|"runtime",
// 00_common.cue — a step-EXECUTION-legality enum) and from the build-vocabulary
// #PhaseSet/#PhaseTemplates (the prepare/install/cleanup template set): this
// is the RUN lifecycle, never a build phase nor an exec context. @go(-): NO
// Go alias is emitted for the def name — `Phase` is already TAKEN in the spec
// package by the build-vocabulary IR enum (spec/ir_enums.go,
// PhasePrepare/PhaseInstall/PhaseCleanup), so the two referencing fields carry
// explicit @go(type=) pins (`[]string` / `string`) instead — the scalar-collapse
// contract of scalar_aliases.go (hand-written, never generated).
#Phase: or(_instrumentPhaseWord) @go(-)

// #Instrument is one recording attached to a run: what it records.
#Instrument: {record!: or(_recorderWord)}

_recorder: {display: {}, console: {}, log: {}, audio: {}} @vocab(spec)
_recorderWord: [for w, _ in _recorder {w}]

// #EvidenceRow — ONE machine-written evidence-manifest row
// (.check/<bed>/<calver>/evidence.yml), emitted by the bed runner + the
// session providers through the shared evidence path. CLOSED: a misspelled
// field on an emitted row is a typo. Segment elements carry the open `...`
// tail (machine-written spans evolve forward; the #VmDeployState precedent).
#EvidenceRow: {
	// instrument — the venue-scoped capture identity this row belongs to
	// (`<bed>.<member>.<id>`).
	instrument!: string & !=""
	// origin — where the capture came from: a background SESSION the runner
	// owned, a plan STEP that recorded inline, or a structured SUB-RUN
	// (the aggregate of that run).
	origin!: or(_originWord)
	// verb — the capture verb word that produced the artifacts ("spice",
	// "record", "wl", "vnc", "transcode", ...). OPEN — it names a dispatched
	// word, never a closed enum.
	verb!: string & !=""
	// venue — the deploy-tree venue identity the capture ran on (the derived
	// venue word, matching the step venue vocabulary the runner's step venue).
	venue!: string & !=""
	// phase — the run-phase bracket the capture segment sat in.
	phase?: #Phase @go(Phase,type=string)
	// segment — the capture span(s): ONE per run-phase bracket an instrument
	// spanned (a [live, update] instrument yields two).
	segment?: [...#EvidenceSegment]
	// artifact — the produced files: absolute/run-relative path + an OPEN kind
	// word ("mjpeg"|"mp4"|"cast"|"gif"|... — never a closed enum: new capture
	// kinds join the model freely) + optional validator expectations.
	artifact?: [...#EvidenceArtifact]
}

// #EvidenceSegment — ONE capture span (start → stop) with optional frame/byte
// counts. start/stop are flexible strings: a canonical CalVer (#CanonCalVer)
// OR any wall-clock timestamp — the capture span is run time, not a schema
// stamp, so the type is deliberately never pattern-constrained. Machine-
// written; the open `...` tail is the forward-evolution hatch for a state
// record (the #VmDeployState precedent) — which degrades the whole def for
// gengotypes, so the generated `EvidenceRow.Segment []EvidenceSegment` IS
// `[]map[string]any`: the flexible shape the machine-written rows need, with
// CUE still validating start/stop/frames/bytes when present.
#EvidenceSegment: {
	start:  string
	stop:   string
	frames?: int
	bytes?:  int
	...
}

// #EvidenceArtifact — one produced capture artifact. CLOSED: the path + the
// OPEN kind word + the optional validator map (validator semantics — RDD-3
// binding: artifact_not_uniform on video evaluates SOURCE frames pre-encode or
// a pixel-delta threshold on decoded output; exact hashes of transcoded frames
// are vacuous and MUST NOT be authored).
#EvidenceArtifact: {
	path!:       string & !=""
	kind!:       string & !=""
	validators?: {...}
}

// --- vocabulary tables (S3) --------------------------------------------------
// Every closed set of words is a table keyed by word, `<x>Word` is derived from it,
// and the enum an author meets is `or(<x>Word)` — so the table and the enum cannot
// disagree and a new word is ONE row here. `@vocab` names the owner (§3.1): these
// sets are compiled into THIS contract module, so the owner is `spec`.
//
// Each table is named after its word when that name is unique in the schema, and
// `<definition><Field>` when it is not; the comment above it names its site.

// #Phase
_instrumentPhase: {build: {}, live: {}, update: {}, teardown: {}} @vocab(spec)
_instrumentPhaseWord: [for w, _ in _instrumentPhase {w}]
// #EvidenceRow.origin
_origin: {session: {}, step: {}, "sub-run": {}} @vocab(spec)
_originWord: [for w, _ in _origin {w}]
