## Install Surface (what a layer directory holds)

A candy directory can contain any combination of these:

| Artifact | Runs as | Purpose |
|---|---|---|
| `charly.yml` `package:`, `package_repo:`, and `os_override:` | declared package manager | Signed system/manager package and repository shape; validate runtime support on the installed release (see `references/fields-and-package.md`). |
| `charly.yml` `file:` | per-entry `owner:` | Files, directories, links and pinned downloads (see `references/plan-verbs.md`) |
| `charly.yml` `step:` `run:` | per-step `run_as:` | Commands and rendered documents, in order |
| `pixi.toml` / `pyproject.toml` / `environment.yml` | user (builder stage) | Python/conda packages. Multi-stage build. Only one per candy |
| `package.json` | user (builder stage) | npm packages — installed globally via `npm install -g` |
| `Cargo.toml` + `src/` | user (builder stage) | Rust crate — built via `cargo install --path` |
| `build.sh` | user (builder stage) | Optional post-install script for pixi candies. Runs in the pixi builder after `pixi install`. For build-time logic that can't be expressed in pixi.toml (C extension compilation, npm builds, binary patching). |

**Auto-detection:** The build system scans each candy directory for these files. `pixi.toml`, `pyproject.toml`, `environment.yml`, `package.json`, and `Cargo.toml` trigger automatic multi-stage builds — no manual install commands needed. Use `run:` steps only for things those manifests can't express (binary downloads, file copies from `/ctx`, inline config writes, post-install configuration, `go install`, etc.).

**Root vs user rule:** Pixi/npm/cargo builders always run as user — never as root. For `run:` steps, the `run_as:` field per step is explicit: `run_as: root` for system-wide changes, `run_as: ${USER}` for anything under `${HOME}`, or a literal username for custom users (must be created earlier in the same candy via a `command:` step).

---

## Dependencies

This workflow fragment illustrates the wrapped node form accepted by some
releases. It is not an example of the signed candy schema. For that
schema, use the candy body directly, without the `candy:` wrapper. Check
the selected release before copying the rest of the fragment.

Candies declare dependencies via `require`. The generator resolves transitively, topologically sorts, and pulls missing dependencies automatically. Circular dependencies are a validation error.

```yaml
my-app:
  candy:
    require:
      - '@github.com/opencharly/layer-python'
      - '@github.com/opencharly/layer-build-toolchain'
```

### `require` vs `candy` (composition)

| | `require` | `candy` |
|---|---|---|
| Purpose | Prerequisite ordering | Group composition |
| Effect | Ensures dependency is installed first | Splices candies at this candy's position |
| Transitive | Yes — pulls in sub-dependencies | Yes — recursively expands |
| Typical use | Runtime/build prerequisites | Metalayers, candy bundles |

**Common mistake:** `require: [pixi]` when you mean `require: [python]`. The `pixi` candy installs the pixi binary (build tool). The `python` candy installs Python via pixi. Your candy needs Python.

---

## Environment Variables

This workflow fragment illustrates the wrapped node form accepted by some
releases. It is not an example of the signed candy schema. For that
schema, use the candy body directly, without the `candy:` wrapper. Check
the selected release before copying the rest of the fragment.

```yaml
my-app:
  candy:
    env:
      PIXI_CACHE_DIR: "~/.cache/pixi"
      MY_VAR: "value"
    path_append:
      - "~/.pixi/bin"
      - "~/.local/bin"
```

`~` and `$HOME` expand to the resolved home directory at generation time. Setting `PATH` directly in `env` is a validation error — use `path_append`. Later candies override earlier for the same key.

**`env:` vs `var:`:** `env:` is container **runtime** environment (emitted as `ENV` and persists into the running container). `var:` is **build-time** substitution for `${VAR}` references inside the candy's `run:`/`check:` steps — also emitted as `ENV` so BuildKit can substitute in COPY paths, but conceptually scoped to the candy's install. There's no hard rule against using `env:` for both purposes, but keeping them separate makes intent clearer.

**`env:` on a MACHINE venue (`target: local` / `target: vm`).** On the pod/container path `env:` becomes a container `ENV`, visible to every process. On a machine venue there is no such process-wide environment: charly writes each candy's `env:` to `~/.config/charly/env.d/<candy>.env` and sources it from a managed block in the shell init. Since a NON-interactive command (`ssh <box> <cmd>`, a deploy `run:`/`check:`, or a `command:` check probe) never reads `~/.bashrc`, charly prefixes every non-interactive machine-venue command with a preamble that sources the venue user's own env.d — so a candy's `env:` reaches the SAME places the container `ENV` would. Two consequences for authoring: (a) a `check:` that asserts a candy's `env:` (e.g. `command: printenv MY_VAR`) works identically on a pod and on a VM/local venue; (b) the preamble runs at USER scope only — a `sudo` (root) step does not source the user's env.d, because `sudo` resets `HOME` and a candy's `env:` is the deploying user's, not root's.

**`env:` is a MAP, not a list — everywhere** (candies, boxes, AND deploys). The parser decodes it as `map[string]string`, not `[]string`. Authoring it as `- KEY=value` fails with `cannot unmarshal !!seq into map[string]string` at `charly box validate`. Always use map form:

```yaml
# ❌ WRONG — parser rejects the list shape
env:
  - CHARLY_PROJECT_DIR=/workspace
  - GOPATH=~/go

# ✓ RIGHT — map form
env:
  CHARLY_PROJECT_DIR: "/workspace"
  GOPATH: "~/go"
```

The `charly-mcp` candy is the canonical example of the map form used to thread a container-level env var into the MCP server process via supervisord.

---
