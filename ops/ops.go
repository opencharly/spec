// Package ops (github.com/opencharly/spec/ops, #55 import-purity) holds the operation selectors
// the container engine still passes to an engine plugin. It is a fabric
// slice of the spec contract module — pure Go data over spec, no heavy deps (#55 Rule 2). The
// selectors a plugin answered before the one method-table service are gone with that transport;
// what remains is the engine's own argument vocabulary until the engine rows are named by the
// table too.
package ops

// Operation selectors (the op.Op / InvokeRequest.Op wire value). Each provider class uses
// the subset it needs. This is the SINGLE SOURCE for the selectors (R3): charly's package
// main aliases these (provider.go), and an out-of-tree / compiled-in plugin's Invoke
// dispatch compares req.GetOp() against them — so a kind candy checks ops.OpLoad, a
// step/deploy candy ops.OpEmit/ops.OpExecute, a builder candy ops.OpResolve.
const (
	OpRun      = "run"      // verb: run a check / live-container probe → CheckResult
	OpLoad     = "load"     // kind: decode a node into its typed entity
	OpValidate = "validate" // kind: closed/concrete CUE validation → Diagnostics
	OpEmit     = "emit"     // deploy/step: emit an InstallPlan / Containerfile fragment
	OpExecute  = "execute"  // deploy/step: execute against a venue (streamed)
	OpResolve  = "resolve"  // builder: resolve a builder image + steps (build-time multi-stage)

	// OpCompile is the K4-B deploy-COMPILE selector (command:deploy): the host's
	// deployAddCmd.compileNodePlans computes the per-node selection and Invokes the
	// command:deploy plugin's OpCompile with a spec.DeployCompileRequest; the plugin
	// re-hydrates the resolved-project envelope (InvokeProvider("build","project", OpResolve), which
	// returns that same envelope) +
	// loops deploykit.BuildDeployPlan, returning []spec.InstallPlanView the host
	// re-materializes. A generic action selector (never a provider word — F11).
	OpCompile = "compile"

	// OpContent is a KIND's owned-content selector (M1, Content -> IR): the build/deploy kit sends
	// a spec.OwnedContentRequest naming one box's composed candies, the image user and the kind's
	// authored nodes in that box's scope; the kind replies with the files its nodes contribute
	// (staged into the image, or applied as FileSteps on a machine venue) and any OCI labels they
	// add. Dispatched only to a kind whose capability declares `contents`.
	OpContent = "content"

	// OpCollectContext + OpReverse are the DEPLOY-TIME builder-IR legs of an externalized
	// detection-builder plugin (cargo/npm/pixi/aur). A builder's build-time multi-stage is
	// resolved by its OpResolve leg (C10); these two carry the per-builder deploy-time IR
	// shim — the stage-context the compiler records on a BuilderStep + that step's teardown
	// ops — out-of-process. BOTH are invoked HOST-SIDE in the build PRE-PASS (BEFORE the pure
	// BuildDeployPlan compile reads the result), never inside the pure compiler.
	OpCollectContext = "collect-context" // builder: per-candy stage-context keys → BuilderCollectReply
	OpReverse        = "reverse"         // builder: teardown ops for a resolved stage context → BuilderReverseReply

	// F6 — the SUBSTRATE LIFECYCLE selectors (host→plugin on Provider.Invoke): a deploy
	// substrate plugin brings its OWN host-side venue lifecycle. PrepareVenue/VenueExecutor
	// return a VenueDescriptor the HOST re-materializes into a real DeployExecutor (the live
	// executor never crosses the wire); the rest carry name/node/opts in, error/spec.DeployTargetStatus out.
	OpPrepareVenue     = "prepare-venue"     // lifecycle: build the venue → VenueDescriptor (re-materialized host-side)
	OpTeardownExecutor = "teardown-executor" // lifecycle: the executor for Del → VenueDescriptor
	OpPostTeardown     = "post-teardown"     // lifecycle: drop venue artifacts (image/domain)
	OpStart            = "start"             // lifecycle: start the venue
	OpStop             = "stop"              // lifecycle: stop the venue
	OpLogs             = "logs"              // lifecycle: stream venue logs
	OpShell            = "shell"             // lifecycle: NON-interactive in-container exec CAPTURE (charly service — output-in-reply); interactive shell is OpAttach
	OpAttach           = "attach"            // F12 lifecycle: LIVE-STDIO attach — charly shell (-it TTY) + charly cmd (-i, stdin piped). The plugin exec.RunInteractive's a host-resolved #PodLiveStdioPlan.script; the host reverse-server holds the operator's terminal (stdio never crosses the wire)

	// OpConfigSetup / OpConfigRemove are the P13-KERNEL config-BODY selectors: the deploy:pod
	// plugin's Invoke handles these carrying #PodConfigSetupRequest / #PodConfigRemoveRequest
	// VERBATIM as Params — the direction-flip counterpart of OpConfigWrite (which stayed
	// host-initiated/plugin-rendered). candy/plugin-pod's config leaves dispatch these ops
	// peer-to-peer via InvokeProvider (the pattern candy/plugin-deploy/from_box_pod.go proves),
	// threading HostEnvJSON as DATA on the OpRun envelope. The plugin runs the ported
	// BoxConfigSetupCmd/BoxConfigRemoveCmd orchestration in its own code.
	OpConfigSetup  = "config-setup"
	OpConfigRemove = "config-remove"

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

	OpStatusCollect = "status-collect" // command:status: programmatic status collection → []spec.DeploymentStatus (distinct from lifecycle OpStatus)

	// OpPreresolve is the generalized host-side deploy preresolver (F6): a substrate plugin
	// declares a preresolve step the host runs BEFORE apply, returning the opaque JSON the host
	// ships in DeployVenue.Substrate (the wire-backed generalization of the in-core kubernetes
	// preresolver).
	OpPreresolve = "preresolve"

	// OpEphemeralRegister / OpEphemeralTeardown are the command:deploy EPHEMERAL-LIFECYCLE
	// selectors (FINAL/K5 unit 6a): the host Invokes these as the first action of an ephemeral
	// deploy's Add and the last action of its Del, mirroring OpCompile's host→plugin dispatch
	// shape (a generic action selector, never a provider word — F11).
	OpEphemeralRegister = "ephemeral-register"
	OpEphemeralTeardown = "ephemeral-teardown"

	// OpDeployDispatch is the command:deploy S3b selector: the ONE generic host→plugin envelope
	// every UnifiedDeployTarget/LifecycleTarget method (Add/Update/Del/Start/Stop/Status/Logs/
	// Shell/Attach/Rebuild) dispatches through, discriminated by
	// spec.DeployTargetDispatchRequest.Op — a generic action selector (never a provider word,
	// F11), mirroring OpCompile's shape but carrying TEN former methods through ONE wire pair
	// instead of ten (R3 — the project rulebook's "generic over ad-hoc"). Core's thin
	// ResolveTarget proxy (charly/unified_targets.go) Invokes this; candy/plugin-fleet's handler
	// switches on Op and reaches the ACTUAL deploy-substrate provider (pod/vm/local/kubernetes)
	// via its OWN sdk.Executor.InvokeProvider (S1) — core never talks to the substrate directly
	// once this lands.
	OpDeployDispatch = "deploy-dispatch"

	// OpVerifyChecks is the command:check selector for the DEPLOY-VERIFY drive (#55 CHECK-ENGINE
	// cone, Unit 2): the host threads a live venue executor (flattened to a spec.VenueDescriptor)
	// over the in-proc reverse channel and asks the COMPILED-IN command:check to run a deploy-scope
	// check pass PLUGIN-SIDE — the deploy-lifecycle Test path (spec.VerifyChecksRequest.Ops → a raw
	// kit.Runner.Run pass) and the `target: local` --verify path (spec.VerifyChecksRequest.Plan → a
	// kit.RunPlan pass, plugin-rebuilt env/host-vars/target-resolver). This is what sheds charly
	// core's checkrun.go + planrun_adapter.go sdk/kit imports (the in-proc check-runner construction
	// moved plugin-side). The reply is the sanctioned sdk/kit []StepResult wire. A generic drive
	// selector, never a provider word (F11).
	OpVerifyChecks = "verify-checks"

	// EphemeralPanicMarker prefixes an error the command:deploy plugin converts from a
	// RECOVERED PANIC inside OpEphemeralRegister/OpEphemeralTeardown (RCA #5, FINAL/K5 unit 6a —
	// a nil-map write panic in persistEphemeralRuntime was previously UNRECOVERED and vanished
	// silently: the deploy still reported PASS). A STRING marker (not a typed Go error) because
	// this classification must survive the Provider.Invoke wire boundary dual-placement demands
	// stay portable — command:deploy is compiled-in TODAY, but the SAME code must behave
	// identically if ever served out-of-process, where only a string error crosses gRPC. The
	// host-side caller (charly's registerEphemeralIfMarked) checks for this marker to distinguish
	// a PANIC (a genuine bug — must FAIL the whole deploy Add, never silently continue) from an
	// ORDINARY registration error (e.g. systemd-run missing — an expected condition that stays a
	// soft, logged warning, unchanged).
	EphemeralPanicMarker = "ephemeral op panic:"
)
