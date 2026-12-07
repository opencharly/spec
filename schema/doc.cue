package schema

import "list"

// CUE schema for the `doc` KIND — the one documentation-site node of a repository: which
// repositories the site documents beyond the project's own, which reference projections it
// emits, which hand-authored trees the generated pages sit beside, and the landing page's
// source. A `doc:` node is a top-level entity, `<name>: {doc: <#Doc body>}`, discovered by
// the same walk that surfaces `skill:`, `hook:` and `marketplace:` entities, and served by
// the documentation plugin (candy/plugin-docs).
//
//   - release_repo / extra_repo — repositories documented beside the project's own
//     closure, each resolved at its newest release when the site is generated (D-REF-7).
//     A release repository is one the product ships; an extra repository is documented
//     without being shipped.
//   - projection — the reference projections the site emits (all of them by default).
//   - hand_authored — the hand-written trees of the site; the generator never writes them.
//   - landing — the document the landing page is projected from.
#Doc: close({
	description!:   #Text
	release_repo?:  #RepoSet @go(ReleaseRepo,type=[]string)
	extra_repo?:    #RepoSet @go(ExtraRepo,type=[]string)
	projection:     *_docProjectionWord | [...or(_docProjectionWord)] & list.UniqueItems() @go(Projection,type=[]string)
	hand_authored?: #TextSet @go(HandAuthored,type=[]string)
	landing:        *"README.md" | #Text
})

// The reference projections a documentation site emits — one row per page set.
//   recipe   — every skill and its reference pages
//   cli      — one page per command word
//   registry — every reserved word mapped to the plugin that serves it
//   candy    — every defined candy
//   box      — every defined box
//   plugin   — every plugin: its providers, placement and schema
//   landing  — the landing page
_docProjection: {recipe: {}, cli: {}, registry: {}, candy: {}, box: {}, plugin: {}, landing: {}} @vocab(spec)
_docProjectionWord: [for w, _ in _docProjection {w}]
