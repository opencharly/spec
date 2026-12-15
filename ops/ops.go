// Package ops (github.com/opencharly/spec/ops, #55 import-purity) holds the selectors the
// container engine still passes to an engine plugin: its own argument vocabulary, pure Go data over
// spec, no heavy deps (#55 Rule 2). The selectors a plugin answered before the one method-table
// service are gone with that transport; the engine's stay until the engine rows are named by the
// table too.
package ops

const (
	// OpEngineDescribe / OpEngineBinary / OpEngineGPURunArgs / OpEngineStartPlan /
	// OpEngineUnitEmit / OpEngineNetworkEnsure are the `engine` provider-class selectors
	// (spec/schema/engine.cue). A compiled-in engine:podman / engine:docker provider (and
	// the out-of-process engine:containerd plugin) dispatches req.GetOp() against these,
	// decoding the matching spec.Engine*Request and returning the spec.Engine*Reply. The
	// values are the op NAMES the engine.cue doc comments use ("describe", "binary",
	// "gpu_args", "start_plan", "unit_emit", "network_ensure"); none collides with another
	// selector's value. They are generic action selectors, never provider words (F11).
	OpEngineDescribe      = "describe"       // engine: the capability envelope → spec.EngineDescribeReply
	OpEngineBinary        = "binary"         // engine: name→CLI binary → spec.EngineBinaryReply
	OpEngineGPURunArgs    = "gpu_args"       // engine: vendor-GPU passthrough argv → spec.EngineGPURunArgsReply
	OpEngineStartPlan     = "start_plan"     // engine: container launch argv + mode → spec.EngineStartPlanReply
	OpEngineUnitEmit      = "unit_emit"      // engine: supervision unit file contents → spec.EngineUnitReply
	OpEngineNetworkEnsure = "network_ensure" // engine: ensure the shared network exists → spec.EngineNetworkEnsureReply

	// EphemeralPanicMarker prefixes an error the deploy command converts from a RECOVERED PANIC in
	// its ephemeral register/teardown work: the panic used to vanish silently while the deploy still
	// reported PASS. It is a STRING marker (not a typed Go error) so the classification crosses a
	// wire boundary unchanged, where only a string error travels. The host-side caller checks for
	// this marker to distinguish a PANIC (a genuine bug — must FAIL the whole deploy Add, never
	// silently continue) from an
	// ORDINARY registration error (e.g. systemd-run missing — an expected condition that stays a
	// soft, logged warning, unchanged).
	EphemeralPanicMarker = "ephemeral op panic:"
)
