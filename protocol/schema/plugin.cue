// Authoritative CUE source for Charly's gRPC transport contract.
// proto/plugin.proto and its language bindings are generated artifacts.
package protocol

import "list"

protocol: {
	"syntax":     "proto3"
	"package":    "charlyplugin"
	"go_package": "github.com/opencharly/spec/proto"
	"doc": """
		The Charly plugin gRPC contract. One Provider service mirrors the unified
		provider interface; typed protobuf messages carry transport, streaming,
		and handshake control while CUE-generated JSON payloads carry domain data.
		"""
	"messages": list.Concat([[
		{
			"name": "Empty"
		},
		{
			"name": "Capabilities"
			"reserved_numbers": [2]
			"fields": [
				{
					"name":   "calver"
					"type":   "string"
					"number": 1
					"doc":    "the plugin's CalVer (CalVer is the version authority)"
				},
				{
					"name":     "provided"
					"type":     "ProvidedCapability"
					"number":   3
					"doc":      "the unit's capabilities + the def validating each input"
					"repeated": true
				},
				{
					"name":   "schema_cue"
					"type":   "string"
					"number": 4
					"doc":    "the unit's package-less, SELF-CONTAINED .cue source text"
				},
				{
					"name":     "requires"
					"type":     "PluginRequirement"
					"number":   5
					"doc":      "the OTHER plugins this unit declares it depends on; the host resolves each (class,word) against the provider registry and connects it declaratively — identically in every placement"
					"repeated": true
				},
			]
		},
		{
			"name": "PluginRequirement"
			"doc":  """
				PluginRequirement — one declared inter-plugin dependency a plugin advertises over
				Describe (the wire twin of the candy `plugin.requires:` entry). The host resolves
				every requirement before the plugin is treated as loaded: a miss connects the peer
				(the lazy-connect chain, driven by declared data) or, when `source` is set, fetches it
				by that candy ref; an unresolvable NON-optional requirement fails the load naming the
				plugin and the missing peer. `optional` turns an absent peer into a recorded skip.
				"""
			"fields": [
				{
					"name":   "class"
					"type":   "string"
					"number": 1
					"doc":    "the peer's ProviderClass (\"verb\"/\"kind\"/...)"
				},
				{
					"name":   "word"
					"type":   "string"
					"number": 2
					"doc":    "the peer's reserved word, e.g. \"enc\""
				},
				{
					"name":   "source"
					"type":   "string"
					"number": 3
					"doc":    "OPTIONAL canonical candy ref for a peer absent from the project's candy closure — fetched declaratively instead of by a call-time ExtraRef"
				},
				{
					"name":   "optional"
					"type":   "bool"
					"number": 4
					"doc":    "when true, an absent peer is recorded and skipped rather than failing the load"
				},
				{
					"name":   "command_parent"
					"type":   "string"
					"number": 5
					"doc":    "set ONLY when the peer is a NESTED class=\"command\" capability: its parent command word (e.g. \"box\"). The peer's registry key is `<class>:<word>:<command_parent>` exactly as elsewhere; \"\" names a top-level capability. Lets a plugin depend on `box feature` distinctly from top-level `feature`."
				},
			]
		},
		{
			"name": "ProvidedCapability"
			"doc":  """
				ProvidedCapability — one served capability plus the CUE def that validates its
				plugin_input. The schema travels with the plugin over Describe (the same channel
				for in-proc builtin and out-of-proc external — zero distinction), so the host
				validates authored plugin_input against `base ++ served` without ever reading a
				candy's schema/ dir. `input_def` is explicit (no Title-case naming convention).
				"""
			"reserved_names": ["primary"]
			"reserved_numbers": [10]
			"fields": [
				{
					"name":   "class"
					"type":   "string"
					"number": 1
					"doc":    "\"verb\" / \"kind\" / \"deploy\" / \"step\" / \"builder\""
				},
				{
					"name":   "word"
					"type":   "string"
					"number": 2
					"doc":    "the reserved word, e.g. \"externalprobe\""
				},
				{
					"name":   "input_def"
					"type":   "string"
					"number": 3
					"doc":    "the CUE def for this word's plugin_input, e.g. \"#ExternalprobeInput\""
				},
				{
					"name":   "step_contract"
					"type":   "StepContract"
					"number": 4
					"doc":    "set ONLY for class=\"step\" (F3): the plugin-declared install-step contract"
				},
				{
					"name":   "structural"
					"type":   "bool"
					"number": 5
					"doc":    "set ONLY for class=\"kind\" (F5): the kind decodes a STRUCTURAL entity (a spec.Deploy member tree -\u003e uf.Deploy) rather than a FLAT body (-\u003e uf.PluginKinds)"
				},
				{
					"name":   "lifecycle"
					"type":   "bool"
					"number": 6
					"doc":    "set ONLY for class=\"deploy\" (F6): the substrate brings its OWN host-side venue lifecycle (PrepareVenue/Start/Stop/...) served over the lifecycle Ops; the host registers a wire-backed substrateLifecycle for it"
				},
				{
					"name":   "preresolve"
					"type":   "bool"
					"number": 7
					"doc":    "set ONLY for class=\"deploy\" (F6): the substrate declares a host-side PRERESOLVE step (OpPreresolve) the host runs before apply, shipping the opaque result in DeployVenue.Substrate"
				},
				{
					"name":   "validates"
					"type":   "bool"
					"number": 8
					"doc":    "set ONLY for class=\"kind\" (F7/C8): the kind serves a deep OpValidate check (returns Diagnostics) BEYOND the static CUE input-def gate; the host dispatches OpValidate at load"
				},
				{
					"name":   "phase"
					"type":   "string"
					"number": 9
					"doc":    "F9: the plugin lifecycle PHASE (sdk.Phase*; \"\" =\u003e runtime default) — the ordered point at which the kernel loads/invokes the plugin; \"bootstrap\" runs BEFORE config validation/migration"
				},
				{
					"name":   "deploy_traits"
					"type":   "DeployTraits"
					"number": 11
					"doc":    "set ONLY for class=\"kind\" (P9): a SUBSTRATE kind's DECLARED deploy behaviour traits, the SINGLE plugin-declared source kit.StampDescent stamps onto node.Descent — the consult sites read the traits off node.Descent instead of switching on the substrate kind word"
				},
				{
					"name":     "subcommands"
					"type":     "CLISubcommand"
					"number":   12
					"doc":      "set ONLY for class=\"command\": the plugin's DECLARED one-level-deep CLI subcommand catalog (name+help). Lets the host build a REAL nested Kong grammar (in place of the opaque `[<args>...]` pass-through holder every command-class capability otherwise gets) and synthesize a dotted \"<word>.<name>\" CLI-model leaf per entry for `charly __cli-model` / MCP tool generation. Empty (the default) preserves today's flat pass-through behavior byte-for-byte."
					"repeated": true
				},
				{
					"name":   "command_model_json"
					"type":   "bytes"
					"number": 13
					"doc":    "CUE #CLIModel JSON for class=command; lets CLI and MCP reflect plugin-owned leaves without importing plugin code"
				},
				{
					"name":   "interactive"
					"type":   "bool"
					"number": 14
					"doc":    "set ONLY for class=\"command\": the command needs a real terminal (stdin/stdout/stderr/TTY) — `shell`, `logs -f`, `mcp serve --stdio`. A command DECLARING this keeps the process-replacing exec lane (the child becomes the process and inherits the terminal); every non-interactive command dispatches through the broker-backed Invoke(OpRun) path so it behaves identically compiled-in and runtime-loaded. Data-driven, never a class-wide exemption."
				},
				{
					"name":   "command_parent"
					"type":   "string"
					"number": 15
					"doc":    "set ONLY for class=\"command\": the PARENT command word this command NESTS under (e.g. \"box\" for `charly box generate`), or \"\" for a top-level command. Part of the capability's IDENTITY (the registry keys a nested command at `<class>:<word>:<parent>` and a top-level one at `<class>:<word>`) and DECLARED by the plugin in its manifest (`command:<word>:<parent>`) + its Describe, NOT inferred from plugin code — so an out-of-process plugin nests exactly like a compiled-in one."
				},
				{
					"name":   "contents"
					"type":   "bool"
					"number": 16
					"doc":    "set ONLY for class=\"kind\": the kind serves OpContent — its nodes contribute content (files, OCI labels) to the boxes whose composed candies own them (M1, Content -> IR). The host publishes these words in the envelope's content_kinds so the build/deploy kit asks exactly these kinds, by word, never by a hard-coded name."
				},
			]
		},
		{
			"name": "CLISubcommand"
			"doc":  """
				CLISubcommand — one DECLARED child of a class="command" capability's own CLI word (F-CLI-NEST).
				A plain name+help pair, not a full grammar: the host renders it as a Kong `cmd:""` child whose
				OWN body is still a pass-through Args leaf (the plugin's real internal flag/positional shape
				stays invisible to the host, exactly like today's flat holder — only the NAMING becomes real).
				A hidden child (hidden=true) is HIDDEN-BUT-REACHABLE: still a real Kong `cmd:""` node tagged
				`hidden:""` (so it DISPATCHES — e.g. the iterate harness's `charly check run-local` re-exec —
				but stays out of `--help` and the CLI model/MCP tool surface).
				"""
			"fields": [
				{
					"name":   "name"
					"type":   "string"
					"number": 1
					"doc":    "the subcommand word, e.g. \"live\", \"boxes\""
				},
				{
					"name":   "help"
					"type":   "string"
					"number": 2
					"doc":    "one-line help text, shown in `--help` and used as the MCP tool description"
				},
				{
					"name":   "hidden"
					"type":   "bool"
					"number": 3
					"doc":    "hidden-but-reachable: the host renders a hidden child with a Kong `hidden:\"\"` tag — it is still a REAL dispatchable cmd node, but `--help` and the CLI model (MCP) keep it invisible, mirroring the `hidden:\"\"` tag on the plugin's own grammar struct field (KongSubcommands derives it)"
				},
			]
		},
		{
			"name": "DeployTraits"
			"doc":  """
				DeployTraits — a SUBSTRATE kind's DECLARED deploy behaviour (P9), advertised per substrate
				word over Describe and stamped by kit.StampDescent onto the node's DescentDescriptor. This is
				the SINGLE plugin-declared source for "how does this substrate behave in the deploy chain",
				so the kernel consults it BY TRAIT (off node.Descent) — never by switching on the kind word.
				Canonical table: pod=container+image_backed+image_context; vm=ssh+machine_venue+exclusive_venue;
				local=shell+machine_venue; kubernetes=shell+image_context+leaf_only; zero value =
				external-in-place. Empty/absent for every non-kind (or non-substrate kind) capability.
				"""
			"fields": [
				{
					"name":   "venue"
					"type":   "string"
					"number": 1
					"doc":    "\"container\" | \"ssh\" | \"shell\" | \"parent\" | \"none\": how commands physically execute in this substrate's venue"
				},
				{
					"name":   "image_backed"
					"type":   "bool"
					"number": 2
					"doc":    "the substrate runs a baked OCI image (pod)"
				},
				{
					"name":   "image_context"
					"type":   "bool"
					"number": 3
					"doc":    "the substrate composes over an image build context (pod overlay, kubernetes manifests)"
				},
				{
					"name":   "machine_venue"
					"type":   "bool"
					"number": 4
					"doc":    "the substrate is a full machine with a system init (host/vm/local) — services render as systemd units, not a container init"
				},
				{
					"name":   "exclusive_venue"
					"type":   "bool"
					"number": 5
					"doc":    "the substrate holds an exclusive host-resource lease boundary (vm)"
				},
				{
					"name":   "leaf_only"
					"type":   "bool"
					"number": 6
					"doc":    "the substrate is a deploy-chain LEAF — it cannot be descended into (kubernetes)"
				},
				{
					"name":   "bracketed_lifecycle"
					"type":   "bool"
					"number": 7
					"doc":    "the substrate's Start/Stop accept direct-mode CLI opts AND need the Q1 resource-arbiter claim bracketed around the dispatch (pod); a substrate that manages its own venue lifecycle + resource claim (vm) leaves this false"
				},
				{
					"name":   "bed_target"
					"type":   "bool"
					"number": 8
					"doc":    "the substrate is a valid kind:check bed target (pod/vm/local); kubernetes and unknown words are not"
				},
				{
					"name":   "supports_ephemeral"
					"type":   "bool"
					"number": 9
					"doc":    "the substrate's Add/Del path wires the ephemeral register/teardown seam (TTL timer + charly.yml persistence) — vm only today"
				},
				{
					"name":   "supports_from_snapshot"
					"type":   "bool"
					"number": 10
					"doc":    "the substrate has a backing chain from_snapshot restores from — vm only"
				},
				{
					"name":   "host_json"
					"type":   "bytes"
					"number": 11
					"doc":    "the D-NEST-7 host row this kind adds to a parent it is nested in (#DeployTraits.host), as CUE #Need JSON — the same bytes-carrier pattern as command_model_json, so a shape the contract declares reaches the host's trait snapshot and no field is silently dropped at the wire"
				},
			]
		},
		{
			"name": "StepContract"
			"doc":  """
				StepContract — a class="step" plugin's DECLARED install-step contract (F3): where the
				step's effect lands (scope) + where its commands execute (venue) + the opt-in gate it
				needs. This is what makes an external step kind a first-class IR step whose privilege /
				gating the host applies WITHOUT a compiled-in case (the open default arm). Reverse is NOT
				declared — an external step's teardown ops are DYNAMIC, recorded from its OpExecute reply
				(the same record-and-replay as ExternalPluginStep). Empty/absent for non-step capabilities.
				"""
			"fields": [
				{
					"name":   "scope"
					"type":   "string"
					"number": 1
					"doc":    "\"system\" | \"user\" | \"user-profile\""
				},
				{
					"name":   "venue"
					"type":   "int32"
					"number": 2
					"doc":    "Venue enum: 0=host-native, 1=container-builder, 2=skip"
				},
				{
					"name":   "gate"
					"type":   "string"
					"number": 3
					"doc":    "\"\" | \"allow-repo-changes\" | \"allow-root-tasks\" | \"with-services\""
				},
				{
					"name":   "emits"
					"type":   "bool"
					"number": 4
					"doc":    "F-STEP-EMIT: the step produces a build-context Containerfile FRAGMENT (Invoke(OpEmit)); the pod-overlay OCITarget bakes it. false =\u003e deploy-only step (no build fragment; OCITarget skips it)"
				},
				{
					"name":   "plugin_paths"
					"type":   "bool"
					"number": 5
					"doc":    "STEP-PLUGIN-PATHS (opencharly/charly#1131): the host hands this step the CONNECTED PLUGIN SET it resolved, as PATHS, in the step input under spec.ConnectedPluginsInputKey. Opt-IN because the input is validated against the plugin's own (usually closed) schema, so the key must be declared there too. false =\u003e the payload is the authored input, untouched."
				},
			]
		},
		{
			"name": "InvokeRequest"
			"fields": [
				{
					"name":   "reserved"
					"type":   "string"
					"number": 1
					"doc":    "the reserved word, e.g. \"exampleprobe\",\"cdp\",\"local\""
				},
				{
					"name":   "op"
					"type":   "string"
					"number": 2
					"doc":    "operation selector for the word's class"
				},
				{
					"name":   "params_json"
					"type":   "bytes"
					"number": 3
					"doc":    "the CUE-generated params (Op for verbs/steps; entity for kinds)"
				},
				{
					"name":   "env_json"
					"type":   "bytes"
					"number": 4
					"doc":    "snapshotCheckEnv / venue descriptor (serializable invocation ctx)"
				},
				{
					"name":   "class"
					"type":   "string"
					"number": 5
					"doc":    "the ProviderClass (\"verb\"/\"kind\"/...) — words aren't unique across classes"
				},
				{
					"name":   "executor_broker_id"
					"type":   "uint32"
					"number": 6
					"doc":    "E3b: the go-plugin broker id the host serves ExecutorService on for a deploy/step/builder op; 0 = none (verb/kind ops need no executor)"
				},
				{
					"name":   "command_parent"
					"type":   "string"
					"number": 7
					"doc":    "set ONLY for a NESTED class=\"command\": the parent command word, so the target resolves by its full identity `<class>:<word>:<command_parent>` (a nested command is never reachable by its bare word). Empty/absent — a top-level provider."
				},
			]
		},
		{
			"name": "InvokeReply"
			"doc":  "CheckResult / InstallPlan / Diagnostics, JSON"
			"fields": [
				{
					"name":   "result_json"
					"type":   "bytes"
					"number": 1
				},
			]
		},
		{
			"name": "BindRequest"
			"doc":  "the marshalled #BindInput — `need`, `provided_by`, `deployment`, all three from schema/bind.cue (spec#352). Carried as JSON in bytes, exactly as InvokeRequest carries params_json."
			"fields": [
				{
					"name":   "input_json"
					"type":   "bytes"
					"number": 1
				},
				{
					"name":   "executor_broker_id"
					"type":   "uint32"
					"number": 2
					"doc":    "the go-plugin broker id the host serves ExecutorService on for this call (as InvokeRequest.executor_broker_id): the type owner reaches the host's get/put/state_commit and the deployment's venue through it while it delivers the binding (DESIGN §4.6, D-PROTO-12); 0 = none"
				},
			]
		},
		{
			"name": "BindReply"
			"doc":  "the marshalled #BindOutput — `binding`, the HANDLE the type owner mints for this pairing, opaque to core and the only thing a later `unbind` can name. ONE field, mirroring InvokeReply: a failure crosses as the gRPC status, never as a reply field."
			"fields": [
				{
					"name":   "output_json"
					"type":   "bytes"
					"number": 1
				},
			]
		},
		{
			"name": "UnbindRequest"
			"doc":  "the marshalled #UnbindInput — the binding handle the owner minted at bind. JSON in bytes, like every other domain payload on this wire."
			"fields": [
				{
					"name":   "input_json"
					"type":   "bytes"
					"number": 1
				},
				{
					"name":   "executor_broker_id"
					"type":   "uint32"
					"number": 2
					"doc":    "the go-plugin broker id the host serves ExecutorService on for this call (as InvokeRequest.executor_broker_id): the type owner reaches the host's get/put/state_commit and the deployment's venue through it while it removes what it delivered (DESIGN §4.6, D-PROTO-12); 0 = none"
				},
			]
		},
		{
			"name": "StoreGetRequest"
			"doc":  "the marshalled #StoreKey (schema/store.cue, DESIGN.cue:1425) — the host `get` input: exactly one store, by its key. JSON in bytes, like every domain payload on this wire."
			"fields": [
				{
					"name":   "input_json"
					"type":   "bytes"
					"number": 1
				},
			]
		},
		{
			"name": "StoreGetReply"
			"doc":  "the marshalled #StoreValue — the entry, keyed by its store. A missing entry crosses as gRPC NotFound, never as an empty value."
			"fields": [
				{
					"name":   "output_json"
					"type":   "bytes"
					"number": 1
				},
			]
		},
		{
			"name": "StorePutRequest"
			"doc":  "the marshalled #PutInput (DESIGN.cue:1429-1432, D-PROTO-13) — the value, keyed by its store, with its key unless the store is content-addressed. `config` has no put arm (D-STORE-2)."
			"fields": [
				{
					"name":   "input_json"
					"type":   "bytes"
					"number": 1
				},
			]
		},
		{
			"name": "StorePutReply"
			"doc":  "the marshalled #PutOutput — the digest of the value written."
			"fields": [
				{
					"name":   "output_json"
					"type":   "bytes"
					"number": 1
				},
			]
		},
		{
			"name": "StateCommitRequest"
			"doc":  "the marshalled #StateCommitInput (DESIGN.cue:1453) — a deployment's state records replaced together, guarded by the revision the caller read (D-DEP-4, D-DEP-5). A stale revision crosses as gRPC Aborted."
			"fields": [
				{
					"name":   "input_json"
					"type":   "bytes"
					"number": 1
				},
			]
		},
		{
			"name": "Frame"
			"doc":  "one streamed result frame (single-shot sends one)"
			"fields": [
				{
					"name":   "result_json"
					"type":   "bytes"
					"number": 1
				},
			]
		},
		{
			"name": "ChannelFrame"
			"doc":  "ChannelFrame is the generic, bidirectional provider process channel. Domain payloads remain CUE-generated JSON; this envelope owns ordering, flow control, terminal data, and lifecycle signals without naming a runtime or transport."
			"fields": [
				{
					"name":   "request_id"
					"type":   "string"
					"number": 1
					"doc":    "stable idempotency/correlation key for the channel"
				},
				{
					"name":   "sequence"
					"type":   "uint64"
					"number": 2
					"doc":    "monotonic sender sequence; zero is reserved for an unsequenced open"
				},
				{
					"name":   "ack_sequence"
					"type":   "uint64"
					"number": 3
					"doc":    "highest contiguous peer sequence consumed"
				},
				{
					"name":   "kind"
					"type":   "string"
					"number": 4
					"doc":    "open|stdin|stdout|stderr|terminal|status|resize|signal|ack|cancel|exit|error|resync"
				},
				{
					"name":   "class"
					"type":   "string"
					"number": 5
					"doc":    "provider class, set on open"
				},
				{
					"name":   "reserved"
					"type":   "string"
					"number": 6
					"doc":    "provider word, set on open"
				},
				{
					"name":   "op"
					"type":   "string"
					"number": 7
					"doc":    "provider operation, set on open"
				},
				{
					"name":   "payload_json"
					"type":   "bytes"
					"number": 8
					"doc":    "CUE-generated domain payload or structured status"
				},
				{
					"name":   "data"
					"type":   "bytes"
					"number": 9
					"doc":    "binary-safe process or terminal bytes; never shell-interpreted"
				},
				{
					"name":   "name"
					"type":   "string"
					"number": 10
					"doc":    "canonical key, signal, stream, or status name"
				},
				{
					"name":   "cols"
					"type":   "uint32"
					"number": 11
				},
				{
					"name":   "rows"
					"type":   "uint32"
					"number": 12
				},
				{
					"name":   "exit_code"
					"type":   "int32"
					"number": 13
				},
				{
					"name":   "error"
					"type":   "string"
					"number": 14
				},
				{
					"name":   "target_json"
					"type":   "bytes"
					"number": 15
					"doc":    "CUE-generated generic target chain, set on open"
				},
				{
					"name":   "replay_from"
					"type":   "uint64"
					"number": 16
					"doc":    "first sequence requested during attach/resynchronization"
				},
			]
		},
		{
			"name": "InvokeProviderRequest"
			"doc":  """
				InvokeProviderRequest mirrors InvokeRequest minus the broker id (the host already holds the
				reverse context): dispatch op `op` on provider (class, reserved) with params/env (F10).
				"""
			"fields": [
				{
					"name":   "class"
					"type":   "string"
					"number": 1
				},
				{
					"name":   "reserved"
					"type":   "string"
					"number": 2
				},
				{
					"name":   "op"
					"type":   "string"
					"number": 3
				},
				{
					"name":   "params_json"
					"type":   "bytes"
					"number": 4
				},
				{
					"name":   "env_json"
					"type":   "bytes"
					"number": 5
				},
				{
					"name":   "venue_descriptor_json"
					"type":   "bytes"
					"number": 6
					"doc":    """
						OPTIONAL marshalled spec.VenueDescriptor (S1 — the venue-scoped-executor-session
						seam). The calling plugin supplies its OWN self-described venue (shell or ssh) when
						it wants the target provider Invoked WITH a live executor but holds no enclosing
						executor of its own to forward (e.g. a verb/kind Invoke with no deploy-context
						broker). On presence, the host re-materializes a FRESH DeployExecutor from the
						descriptor (venueFromDescriptor) and threads THAT onto the nested InvokeWithExecutor
						call instead of the caller's own executor. Empty/absent — byte-identical prior
						behavior (the caller's own executor, if any, is forwarded as before).
						"""
				},
				{
					"name":   "extra_ref"
					"type":   "string"
					"number": 7
					"doc":    """
						OPTIONAL canonical candy ref (S3b — the Pass-2 lazy-connect gap). The host's
						InvokeProvider handler falls back to connectPluginByWordRef(class, word, extraRef)
						on a registry miss (S2); passing "" only ever reaches Pass-1 (the calling project's
						own candy closure) — a target declared nowhere in that closure but resolvable via an
						explicit @github canonical ref (the same Pass-2 fetch the credential/vm/kube host
						adapters already use) needs this field set. Empty/absent — byte-identical S2
						behavior (Pass-1 only).
						"""
				},
				{
					"name":   "command_parent"
					"type":   "string"
					"number": 8
					"doc":    """
						set ONLY when the target is a NESTED class="command" capability: its parent
						command word (e.g. "box" for `charly box validate`). The host resolves the target
						by its full identity `<class>:<word>:<command_parent>` — a nested command is never
						reachable by its bare word alone, so a peer invoking one names the parent exactly
						as the CLI grammar and the registry key do. Empty/absent — a top-level target.
						"""
				},
			]
		},
		{
			"name": "HostBuildRequest"
			"doc":  """
				HostBuildRequest names a registered host-builder `kind` (e.g. "plugin-binary", and — added by
				M13/M14 — "kustomize"/"image") + an opaque `spec_json` it interprets (F10). HostBuildReply
				carries the builder's opaque result (e.g. an artifact path/handle JSON) or an error.
				"""
			"fields": [
				{
					"name":   "kind"
					"type":   "string"
					"number": 1
				},
				{
					"name":   "spec_json"
					"type":   "bytes"
					"number": 2
				},
			]
		},
		{
			"name": "DescribeProviderRequest"
			"doc":  """
				DescribeProviderRequest (K5-A item 2): ask the host for the CACHED capability
				metadata of another provider by (class, word) — no live Describe round-trip, no
				Invoke. This is what a plugin needs to make a routing DECISION about a peer
				provider (e.g. "does class:step word X declare Emits=true?") without holding its
				own copy of the provider registry — the same registry-consult gap InvokeProvider
				solves for DISPATCH, DescribeProvider solves for METADATA. class/word are DATA (the
				F11 uniform-API invariant): the RPC itself never names a plugin word.
				"""
			"fields": [
				{
					"name":   "class"
					"type":   "string"
					"number": 1
				},
				{
					"name":   "word"
					"type":   "string"
					"number": 2
				},
			]
		},
		{
			"name": "DescribeProviderReply"
			"doc":  """
				found=false means (class, word) resolves to no CONNECTED provider (mirrors
				InvokeProvider's own "provider not connected" failure mode, but as a query result
				rather than an RPC error — a plugin routing decision often wants to distinguish
				"not found" from a transport failure). step_contract is populated only when the
				resolved provider is class="step" AND declares one (F3) — absent/nil for every
				other class, exactly like ProvidedCapability.step_contract's own optionality. Kept
				narrowly scoped to StepContract (the ONE cached sub-shape a consumer needs today,
				oci_step_emit.go's relocation) rather than the whole ProvidedCapability — extend
				with additional cached fields only when a consumer actually needs them.
				"""
			"fields": [
				{
					"name":   "found"
					"type":   "bool"
					"number": 1
				},
				{
					"name":   "step_contract"
					"type":   "StepContract"
					"number": 2
				},
			]
		},
		{
			"name": "HostBuildReply"
			"fields": [
				{
					"name":   "result_json"
					"type":   "bytes"
					"number": 1
				},
				{
					"name":   "error"
					"type":   "string"
					"number": 2
				},
			]
		},
		{
			"name": "VenueReply"
			"fields": [
				{
					"name":   "venue"
					"type":   "string"
					"number": 1
				},
			]
		},
		{
			"name": "RunRequest"
			"doc":  "opts_json = EmitOpts, JSON"
			"fields": [
				{
					"name":   "script"
					"type":   "string"
					"number": 1
				},
				{
					"name":   "opts_json"
					"type":   "bytes"
					"number": 2
				},
			]
		},
		{
			"name": "RunReply"
			"doc":  "empty error = success"
			"fields": [
				{
					"name":   "error"
					"type":   "string"
					"number": 1
				},
			]
		},
		{
			"name": "PutFileRequest"
			"doc":  "content placed at path; mode = octal perms; opts_json = EmitOpts"
			"fields": [
				{
					"name":   "path"
					"type":   "string"
					"number": 1
				},
				{
					"name":   "content"
					"type":   "bytes"
					"number": 2
				},
				{
					"name":   "mode"
					"type":   "uint32"
					"number": 3
				},
				{
					"name":   "owner_root"
					"type":   "bool"
					"number": 4
				},
				{
					"name":   "opts_json"
					"type":   "bytes"
					"number": 5
				},
			]
		},
		{
			"name": "PutFileReply"
			"doc":  "empty error = success"
			"fields": [
				{
					"name":   "error"
					"type":   "string"
					"number": 1
				},
			]
		},
		{
			"name": "CaptureReply"
			"doc":  "error = execution failure, NOT a non-zero exit"
			"fields": [
				{
					"name":   "stdout"
					"type":   "string"
					"number": 1
				},
				{
					"name":   "stderr"
					"type":   "string"
					"number": 2
				},
				{
					"name":   "exit_code"
					"type":   "int32"
					"number": 3
				},
				{
					"name":   "error"
					"type":   "string"
					"number": 4
				},
			]
		},
		{
			"name": "LiveReply"
			"doc":  "F12 RunInteractive/RunStream: stdout/stderr/stdin went LIVE to the operator's terminal (host-held), so no buffers — only the session's exit code; error = execution/spawn failure, NOT a non-zero exit (CaptureReply's split, sans buffers)"
			"fields": [
				{
					"name":   "exit_code"
					"type":   "int32"
					"number": 1
				},
				{
					"name":   "error"
					"type":   "string"
					"number": 2
				},
			]
		},
		{
			"name": "GetFileRequest"
			"fields": [
				{
					"name":   "path"
					"type":   "string"
					"number": 1
				},
				{
					"name":   "as_root"
					"type":   "bool"
					"number": 2
				},
				{
					"name":   "opts_json"
					"type":   "bytes"
					"number": 3
				},
			]
		},
		{
			"name": "GetFileReply"
			"fields": [
				{
					"name":   "content"
					"type":   "bytes"
					"number": 1
				},
				{
					"name":   "error"
					"type":   "string"
					"number": 2
				},
			]
		},
		{
			"name": "HostStepRequest"
			"doc":  """
				step_json = ONE spec.InstallStepView (a HOST-ENGINE step kind — Builder, LocalPkgInstall,
				SystemPackages, an act-verb Op, or ExternalPlugin — projected by stepToView); opts_json =
				EmitOpts. reverse_ops_json = the step's recorded []spec.ReverseOp (the plugin folds them
				into its DeployReply for record-and-replay teardown). error = a host-engine/apply FAILURE
				on the venue (the RPC itself succeeds — the failure rides the reply field, like
				RunReply/CaptureReply).
				"""
			"fields": [
				{
					"name":   "step_json"
					"type":   "bytes"
					"number": 1
				},
				{
					"name":   "opts_json"
					"type":   "bytes"
					"number": 2
				},
			]
		},
		{
			"name": "HostStepReply"
			"fields": [
				{
					"name":   "reverse_ops_json"
					"type":   "bytes"
					"number": 1
				},
				{
					"name":   "error"
					"type":   "string"
					"number": 2
				},
			]
		},
		{
			"name": "HTTPDoRequest"
			"doc":  """
				HTTPDoRequest carries the FULL request + per-request policy the host needs to build the
				client (httpClientFor) host-side: ca_pem is the resolved CA PEM bytes (the candy reads its
				authored ca_file host-side and ships the bytes), timeout is a Go duration string ("" = base).
				"""
			"fields": [
				{
					"name":   "method"
					"type":   "string"
					"number": 1
				},
				{
					"name":   "url"
					"type":   "string"
					"number": 2
				},
				{
					"name":   "body"
					"type":   "bytes"
					"number": 3
				},
				{
					"name":         "headers"
					"type":         "string"
					"number":       4
					"map_key_type": "string"
				},
				{
					"name":   "timeout"
					"type":   "string"
					"number": 5
				},
				{
					"name":   "allow_insecure"
					"type":   "bool"
					"number": 6
				},
				{
					"name":   "no_follow_redirects"
					"type":   "bool"
					"number": 7
				},
				{
					"name":   "ca_pem"
					"type":   "bytes"
					"number": 8
				},
			]
		},
		{
			"name": "HTTPDoReply"
			"doc":  """
				HTTPDoReply: status + body + response headers, or a transport-level error (the RPC itself
				succeeds — a failed request rides the error field, like RunReply/CaptureReply).
				"""
			"fields": [
				{
					"name":   "status"
					"type":   "int32"
					"number": 1
				},
				{
					"name":   "body"
					"type":   "bytes"
					"number": 2
				},
				{
					"name":   "header_blob"
					"type":   "string"
					"number": 3
					"doc":    "pre-formatted \"Key: value\\n\" blob (multi-value preserved), matcher-ready"
				},
				{
					"name":   "error"
					"type":   "string"
					"number": 4
				},
			]
		},
		{
			"name": "AddBackgroundRequest"
			"fields": [
				{
					"name":   "pid"
					"type":   "int32"
					"number": 1
				},
			]
		},
		{
			"name": "ResolveEndpointRequest"
			"doc":  "ResolveEndpointRequest: the in-venue TCP port to resolve to a host-reachable address."
			"fields": [
				{
					"name":   "port"
					"type":   "int32"
					"number": 1
				},
			]
		},
		{
			"name": "ResolveEndpointReply"
			"doc":  "ResolveEndpointReply: the host-reachable \"host:port\" addr, or a resolution error."
			"fields": [
				{
					"name":   "addr"
					"type":   "string"
					"number": 1
				},
				{
					"name":   "error"
					"type":   "string"
					"number": 2
				},
			]
		},
		{
			"name": "ResolveGraphicsEndpointRequest"
			"doc":  "ResolveGraphicsEndpointRequest: the graphics kind to resolve (\"vnc\" | \"spice\")."
			"fields": [
				{
					"name":   "kind"
					"type":   "string"
					"number": 1
				},
			]
		},
		{
			"name": "ResolveGraphicsEndpointReply"
			"doc":  """
				ResolveGraphicsEndpointReply: the dialable endpoint. Exactly one of addr / socket is set;
				password is the resolved ticket (empty = no auth). skip=true with skip_message signals a
				deployment with no graphics device of that kind (an N/A skip, not a failure).
				"""
			"fields": [
				{
					"name":   "addr"
					"type":   "string"
					"number": 1
				},
				{
					"name":   "socket"
					"type":   "string"
					"number": 2
				},
				{
					"name":   "password"
					"type":   "string"
					"number": 3
				},
				{
					"name":   "skip"
					"type":   "bool"
					"number": 4
				},
				{
					"name":   "skip_message"
					"type":   "string"
					"number": 5
				},
				{
					"name":   "error"
					"type":   "string"
					"number": 6
				},
			]
		},
		{
			"name": "ResolveImageLabelRequest"
			"doc":  "ResolveImageLabelRequest: the OCI label name to read (e.g. \"ai.opencharly.mcp_provide\")."
			"fields": [
				{
					"name":   "label"
					"type":   "string"
					"number": 1
				},
			]
		},
		{
			"name": "ResolveImageLabelReply"
			"doc":  "ResolveImageLabelReply: the raw label value (\"\" = label absent on the image)."
			"fields": [
				{
					"name":   "value"
					"type":   "string"
					"number": 1
				},
				{
					"name":   "error"
					"type":   "string"
					"number": 2
				},
			]
		},
	], #RowMessages, [#StreamMessage]])
	"services": list.Concat([[], [#Charly]])
}
