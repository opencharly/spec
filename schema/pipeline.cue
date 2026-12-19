package schema

// CUE schema for the `pipeline` KIND's class→route table.
//
// THE KIND BODY IS NOT HERE. `#Pipeline` / `#PipelineValue` and the step / trigger /
// flow defs they are built from belong with the plugin that serves the kind, and they
// live in `plugin-pipeline`'s own CUE module
// (`github.com/opencharly/plugin-pipeline/candy/plugin-pipeline/schema/pipeline.cue`).
// The plugin declares the body def on its `kind` capability (`InputDef: "#PipelineValue"`):
// a `kind` body has ONE home, and it is the plugin's.
//
// WHAT IS HERE, AND WHY. `#PipelineClassRoutes` is a table over THIS module's own
// `#ProviderClassNames` — every class a plugin can be invoked through — so it lives with
// the vocabulary: no plugin sees the whole class vocabulary. `schemagen -mode=vocab`
// extracts this def into `spec.PipelineClassRoutes`, and TestPipelineClassCoverage fails
// when a class has no decided workflow route. It is a contract fact about the VOCABULARY,
// not about the pipeline body.

// #PipelineClassRoutes — the class→route table: how EVERY class in
// #ProviderClassNames is reached from inside a workflow. schemagen emits
// spec.PipelineClassRoutes from it, a @go(-) def extracted into a Go table and never a
// hand-maintained copy, so spec's own TestPipelineClassCoverage (spec/pipeline_test.go)
// fails the build when a provider class has no decided workflow route and when a row
// names a class that is not in the vocabulary: a new class forces the decision.
//
// Each value names the step arm that reaches the class. The lowering special-cases no
// word: it only emits plan steps, argv and entity nodes, so a plugin released tomorrow
// is usable in a workflow with no change here.
#PipelineClassRoutes: {
	"kind":       "entities: — an inline node, or a project entity referenced by include:/task:/workflow:/charly:"
	"driver":     "implicit — core calls a driver's methods for the deployment whose subsystem selects it (DESIGN §4.2, D-DRV-1); no step names a driver"
	"verb":       "step: — a `<word>: <input>` step (single-step sugar is step: with one step)"
	"subcommand": "charly: [argv…] — the command of any subcommand-class plugin; its subcommands belong to that plugin (D-PLUG-1)"
	"type":       "implicit — core binds a capability type at realize (DESIGN §8.3) for the needs, uses and provides of the entities: a workflow deploys; no step invokes bind directly"
	"api":        "implicit — a plugin a step or stage invokes reaches another plugin's api through core's `call` row (DESIGN §5, D-API-1); no step names an api"
} @go(-)
