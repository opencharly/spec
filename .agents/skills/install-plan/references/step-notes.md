## Step notes — the check instance's build under test and two step kinds

Notes for `references/step-kinds.md`: how a check instance installs the build under test (D-CHK-4), and the `ShellSnippetStep` and `ExternalPluginStep` details.

### The check instance's build under test (D-CHK-4)

A check instance installs the build under test; every other deployment installs every package
from its repository, as a system package. The distinction is decided at the compile, in ONE place
(`deploykit.CompileLocalPkgStep` / `ResolveBedPackages`, `sdk/deploykit/install_build.go`):

| Deployment | A package the `charly-packaging` node names | How |
|---|---|---|
| **Check instance** (`charly check run`, `--dev-local-pkg`) | the **running build** | the scan is widened with the node (`CheckInstanceRefs`), the node is found by that ref (`DevPackagingNode`), and a `LocalPkgInstallStep` builds the matched package and variant from the running binary + plugins and installs it; the repo install leaves that one package out |
| **Any other deployment** | the **repository's** copy | no `LocalPkgInstallStep` is compiled; the candy's `distro:` section installs the package from its repository like any other |

The image build reads the same node from `Generator.DevPackaging` (resolved from the envelope for a
check instance) and COPYs the built package in. A build that cannot produce the package
**HARD-ERRORS** — it never falls back to the repository's copy (C5), so a check instance can never
test a stale published binary. How the node is found, and how the section's repositories stay
configured, is in `emit-opts-and-testing.md`, "How a check instance installs the build under
test", which points at the skills that own those rules.

**`ShellSnippetStep` notes:**
- Compiled by `CompileShellSnippetSteps` in `install_build.go` — applies the per-shell-wins-over-generic selection rule from `layer.Shell()`.
- `deploykit.OCITarget` emits a `RUN mkdir -p ... && cat > <dest> <<EOF` heredoc with a sha256-derived end-marker (anti-collision).
- The external `local:` (`candy/plugin-deploy-local`) and `vm:` (`candy/plugin-deploy-vm`) deploy walks — the SAME `kit.WalkPlans`, the vm one over the guest `SSHExecutor` — probe `command -v <shell>` once at the top of the walk; absent shells become VenueSkip-style no-ops with a logged reason. UseDropin=true → whole-file write; UseDropin=false → the kit walk's managed-block splice (`sdk/kit/profile.go`) against the existing rc file with a per-layer marker.
- Reverse: `ReverseOpRmFileSystem` / `ReverseOpRmFileUser` for drop-ins; `ReverseOpRemoveManaged` (with `Extra["marker"]=CandyName`) for managed-block append.
- Round-trip: `LabelShell` (`ai.opencharly.shell`) carries the merged set; `CollectShell` builds it at `charly box build` time, `ExtractMetadata` parses it at deploy time. The label's Deploy section is always empty: the deploy-scope `shell:` overlay is not an authoring field (`#Deploy.shell` and `#DeployShellOverlay` do not exist in `spec/schema/deploy.cue`), and `charly migrate`'s `strip-deploy-shell-overlay` step migrates an authored one away.

**`ExternalPluginStep` notes** (`candy/plugin-installstep/oci_dispatch.go`'s `dispatchExternalPluginVerb` + `charly/plugin_executor_reverse.go`'s `invokeExternalStep`):

- **What it is.** The install-timeline IR node for a plugin-verb `run:` step (authored `<word>: <input>`) whose verb is served by an EXTERNAL (out-of-process) plugin — a `grpcProvider`, not a built-in `TypedStepProvider` (package/service) nor a `ProvisionActor` (the state-provision shell verbs) nor the `command` install verb. It is operator-authorized build/deploy-time plugin execution: the candy author opted in by composing the verb-step.
- **Routing (`compileActOp`, `install_build.go`).** A `plugin:` verb resolves through `providerRegistry.ResolveVerb`; if its provider is NOT a `TypedStepProvider` but DOES satisfy `executorInvoker` (an `InvokeWithExecutor` method, implemented SOLELY by the out-of-process `grpcProvider`), it routes to `ExternalPluginStep`. Every builtin `ProvisionActor` verb and `command` fall through to the generic `RunStep` path, unchanged. The `executorInvoker` capability is the precise discriminator — it mirrors the build-context `BuildEmitter` marker (`provider_verb.go`), placement-agnostic above the registry.
- **EmitOCI — the BUILD venue** (image build / pod-overlay Containerfile): `Invoke(OpEmit)` via the SHARED `invokeOpEmitFragmentOpt` seam (C4 — the SAME path `sdk/deploykit/tasks_render.go`'s `EmitTasks` `case "plugin"` takes for an external verb), splicing the plugin's Containerfile FRAGMENT verbatim. It cannot deploy-execute at build (no live venue); a deploy-only plugin (empty `OpEmit` fragment) fails loudly at `invokeOpEmitFragmentOpt`'s empty-fragment guard, never bakes nothing silently.
- **The DEPLOY venue — the shared `invokeExternalStep` dispatch** (the install runs ON the target, not into an image): there is NO `EmitLocal`/`EmitVM` on `StepProvider` (only `EmitOCI` remains — both deploy venues externalized with `target:local`/`target:vm`). When the external `local:`/`vm:` deploy walk reaches an `ExternalPluginStep` (a host-engine step), the host drives it over `RunHostStep` → `invokeExternalStep` (`charly/plugin_executor_reverse.go`, S4/C4 — the SAME shared dispatch `deploykit.ExternalStep` uses): `Invoke(OpExecute)` over the PLUGIN↔PLUGIN `InvokeProvider` leg (a nested reverse channel delegating to the SAME venue executor), so the plugin runs its deploy-context effect (RunSystem/RunUser) on the real venue it cannot hold across the process boundary, and RETURNS its teardown `ReverseOp`s. The host appends `reply.ReverseOps` to the `CandyRecord` in the HOST-side ledger (keyed by `computeDeployID`, like every external deploy — for a vm deploy too, NOT a guest-side ledger) — record-and-replay: only recorded ops are reversed at `charly deploy del`, reusing the SAME `spec.DeployReply` / `ReverseOp` wire the deploy-substrate dispatch (`plugin-fleet/candy/plugin-fleet/deploy_target.go`, C4) uses. `plugin_input` rides `op.Params` UNWRAPPED; a `spec.DeployVenue` rides `op.Env`. A `DryRun` short-circuits BEFORE the wire call (Invoke IS the apply).
- **`OpExecute` is the deploy-context counterpart of `OpEmit` (build).** Same verb-step, two legs: bake a Containerfile fragment at build (`OpEmit`), or execute the effect on a live `local:`/`vm:` target at deploy (`OpExecute`) — picked by venue, placement-agnostic.
- **`ExternalPluginStep` registers nothing, and there is no provider to register.** The kind has no in-proc `EmitOCI` and no `StepProvider`. The pod-overlay build-emit dispatch is `candy/plugin-installstep`'s `oci-dispatch` word (`dispatchExternalPluginVerb`); the deploy-time side is `charly/plugin_executor_reverse.go`'s `invokeExternalStep`. There is no `registerDedicatedBuiltin` in any module.
