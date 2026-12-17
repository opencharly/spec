package schema

// CUE schema for the `pipeline` KIND's class→route table.
//
// THE KIND BODY IS NOT HERE. `#Pipeline` / `#PipelineValue` and the step / trigger /
// flow defs they are built from belong with the plugin that serves the kind, and they
// live in `plugin-pipeline`'s own CUE module
// (`github.com/opencharly/plugin-pipeline/candy/plugin-pipeline/schema/pipeline.cue`).
// Unit 1 of opencharly/spec#304 moved them there (leg 2), declared the body def on the
// plugin's `kind` capability (`InputDef: "#PipelineValue"`), and this module's last leg
// deleted the twins: a `kind` body has ONE home, and it is the plugin's.
//
// WHAT STAYS, AND WHY. `#PipelineClassRoutes` is a table over THIS module's own
// `#ProviderClassNames` — every class a plugin can be invoked through — so it cannot
// live in a plugin: no plugin sees the whole class vocabulary, and no plugin can run
// spec's vocabulary generator (`internal/schemagen`), which is what extracts this def
// into `spec.PipelineClassRoutes` and fails the build the moment a class is added
// without a decided workflow route. It is a contract fact about the VOCABULARY, not
// about the pipeline body, and it outlives the body's move.

// #PipelineClassRoutes — the class→route table: how EVERY class in
// #ProviderClassNames is reached from inside a workflow. schemagen emits
// spec.PipelineClassRoutes from it (the #ProviderClassNames precedent — a @go(-) def
// extracted into a Go table, never a hand-maintained copy), so spec's own
// TestPipelineClassCoverage (spec/pipeline_test.go) can fail the build the moment a
// provider class is added without a decided workflow route — and the moment a row
// names a class that is not in the vocabulary (R2: a new class must FORCE the
// decision, never silently get no route; and a stale row must not outlive its class).
//
// Each value names the step arm that reaches the class. The lowering special-cases no
// word: it only emits plan steps, argv and entity nodes, so a plugin released tomorrow
// is usable in a workflow with no change here.
#PipelineClassRoutes: {
	"kind":       "entities: — an inline node, or a project entity referenced by include:/task:/workflow:/charly:"
	"verb":       "step: — a `<word>: <input>` step (single-step sugar is step: with one step)"
	"subcommand": "charly: [argv…] — any subcommand-class plugin, incl. nested subcommand:<word>:<parent>"
	"type":       "implicit — core binds a capability type at realize (DESIGN §8.3) for the needs, uses and provides of the entities: a workflow deploys; no step invokes bind directly"
	"api":        "implicit — a plugin a step or stage invokes reaches another plugin's api through core's `call` row (DESIGN §5, D-API-1); no step names an api"
} @go(-)
