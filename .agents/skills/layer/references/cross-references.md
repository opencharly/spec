## Cross-References

- `/charly-image:image` — Adding candies to box definitions; box composition; `data_image:` for data-only bundles; the full MCP-first authoring table including `box set`, `box add-candy`, `box rm-candy`, `box write`, `box cat`.
- `/charly-build:charly-mcp-cmd` — "Authoring tools" table exposing `candy.set`, `candy.add-rpm`, `candy.add-deb`, `candy.add-pac`, `candy.add-aur`, `candy.add-apk` as MCP tools; end-to-end build-from-scratch worked example.
- `/charly-build:generate` — What `charly box generate` actually emits; the per-verb emitter pipeline; `.build/<image>/` layout.
- `/charly-build:validate` — Validation rules (including per-verb step requirements).
- `/charly-build:new` — Scaffolding a new candy directory.
- `/charly-build:build` — Building images (`--no-cache` caveat; multi-stage scratch).
- `/charly-core:charly-config` — Cross-container `env_provide` / `mcp_provide` injection; `env_require` enforcement; `--update-all`; resource caps.
- `/charly-core:deploy` — `charly.yml` `provides:` section; tunnel is charly.yml-only.
- `/charly-check:check` — the candy's `check:` steps (the declarative probes — file/port/http/...) run by `charly check` / `charly check live`; they default to `context: [build]`, set `context: [deploy]` to reference runtime vars like `${HOST_PORT:N}`. The candy's `description:` string is baked into the `ai.opencharly.description` OCI label. **Cross-distro package tests:** use `package_map:` on a `package:` step to resolve distro-specific package names (Fedora `openssh-server` vs Arch `openssh`); see the skill's "Cross-distro package names" section and the worked example in `candy/sshd/charly.yml`.
- `/charly-automation:sidecar` — Sidecars as `env_provide` participants (tailscale `TS_*` filtering).
- `/charly-build:secrets` — Credential store chain for `secret_accept` / `secret_require`.
- `/charly-selkies:chrome` — Canonical consumer of `env_accept` (proxy vars), cgroup resource caps, and a heavy user-phase copy/mkdir step list.
- `/charly-infrastructure:supervisord` — Event listener pattern triggered by resource caps.
- `/charly-tools:charly` — The charly-binary candy (composed by every charly-driving box). Paired with `/charly-coder:charly-mcp` which turns any box into an MCP server exposing the full charly CLI.
- `/charly-coder:charly-mcp` — Reference implementation of a meta-layer composition (`candy: [charly, supervisord]` — no install of its own, just wiring) with bind-mounted project directory and `CHARLY_PROJECT_DIR` env-var plumbing.
- `/charly-internals:generate-source` — Internal architecture of the plan-step emission pipeline (Go side).

---

## Cross-kind name reuse

A candy is a top-level **name-first** node, so within a single document the top-level node names are **globally unique**. Cross-FILE name reuse across SEPARATE discovered files IS still permitted: the same identifier (e.g. `charly-cachyos`) MAY exist as a layer at `candy/charly-cachyos/charly.yml` AND an image at `box/charly-cachyos/charly.yml` simultaneously — both are `candy:` nodes (the image carries `base:`/`from:`; there is no `box:` KIND), routed to distinct internal maps (`uf.Candy` vs `uf.Box`). Verbs disambiguate by command context. When `charly deploy add <name>` resolves a ref where both an image AND a layer with that name exist, the image wins (image-first precedence); use `--add-candy <name>` to explicitly select the layer for an overlay. See the project rulebook "cross-FILE cross-kind reuse is fine, but a single document's top-level node names are GLOBALLY UNIQUE" and `/charly-core:deploy`.

---

## Related skills

- `/charly-build:migrate` — the single idempotent `charly migrate` brings any legacy config (including the former named data/step child-node shape) to the current schema
- `/charly-internals:capabilities` — how the `service:` list is baked into the `LabelService` OCI label
- `/charly-internals:install-plan` — internal IR the loader feeds into build/deploy pipelines
