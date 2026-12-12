---
name: layer
description: Candy authoring, charly.yml, plan steps, pixi.toml, package.json, Cargo.toml,
  or any file under candy/. The authoritative reference for the plan-step verb catalog
  (`run:`/`check:` steps), `var:` substitution, execution order, and per-verb validation.
---
# Layer - Layer Authoring

## When to load

**MUST be invoked** for any work involving candy authoring, `charly.yml`, plan steps, `var:`, `pixi.toml`, `package.json`, `Cargo.toml`, or any file under `candy/`. Invoke this skill BEFORE reading source code or launching Explore agents.

**Workflow position:** Pre-build. Author candies before adding them to boxes. See `/charly-image:image` (composition), `/charly-build:build` (building), `/charly-build:generate` (emission internals).

## Rules that never bend

1. **A candy's files live in the candy's own directory** (`candy/<name>/`), and its
   `charly.yml` is its manifest.
2. **Every authored shape is validated before it is used**: `charly box validate` runs the
   schema and the cross-scope variable checks, and nothing is built on an unvalidated tree.
3. **Plan steps are explicit and ordered**: one verb per step, no YAML anchors, and the order
   you write is the order that runs (`references/substitution-and-order.md`).
4. **`copy:` and `write:` are never conflated**: `copy:` brings a tree, `write:` emits literal
   content (`references/plan-verb-examples.md`).
5. **Secrets are image-owned and never authored inline**; a credential reaches a step through
   the `secret:` declaration (or `secret_accept`/`secret_require` for a cross-image contract)
   (`references/security-and-secrets.md`).
6. **A mount point declares its guest `path` and its `lease`** in the candy; `exclusive` is the
   default, `shared` only for content concurrent writers keep intact, and a shared store is named in
   the candy's `default:` (`references/storage-and-network.md`).
7. **A service declares its `service:` schema**: ports and the entrypoint are declared, never
   implied by a command line (`references/service.md`).
8. **Variables go through `var:` / `${VAR}`** and resolve at deploy time; an authored value
   never hard-codes a runtime path (`references/substitution-and-order.md`).
9. **The `shell:` surface is the one place shell init is authored**, and it is declared, not
   inferred from an image's defaults (`references/shell.md`).

## The procedure

1. Create `candy/<name>/charly.yml` with the `candy:` block: a `description:` and a `plan:`.
2. Declare packages, files and downloads with the catalog verbs — see
   `references/plan-verbs.md` and its worked examples.
3. Declare the runtime surface: `service:`, volumes, security and secrets — see
   `references/service.md`, `references/storage-and-network.md`,
   `references/security-and-secrets.md`.
4. Run `charly box validate` and fix every warning before building.
5. Compose the tree: `charly box build` (or the composing box's build) — see
   `references/install-surface.md`.
6. Prove the entity with its own `plan:` steps (`/charly-check:check` for the bed and the ADE
   rules).

## When it goes wrong

| Symptom | Cause | The ONE action |
|---|---|---|
| `charly box validate` reports an unknown field | a `charly.yml` key that the schema does not define | check the key against `references/fields-and-package.md`; the schema wins |
| a file lands with the wrong content shape | `copy:` and `write:` were mixed up | use `copy:` for a tree and `write:` for literal content (`references/plan-verb-examples.md`) |
| a step runs with a stale or hard-coded path | the value bypassed `var:`/`${VAR}` | declare it and let it resolve at deploy time (`references/substitution-and-order.md`) |
| a service is unreachable from its host | the port or entrypoint was implied rather than declared | declare it in `service:` (`references/service.md`) |
| a store is shared, or not, unexpectedly | the mount point's `lease`, or the `name` in the candy's `default:`, says otherwise | declare `lease: shared` and a `default:` name only for content concurrent writers keep intact (`references/storage-and-network.md`) |

## References

| Load when | File |
|---|---|
| you need the command summary | `references/quick-reference.md` |
| you need the overview, the candy's file layout, or the compact node form | `references/overview.md` |
| you are authoring what a layer directory holds: `copy:`/`install:`, dependencies, environment | `references/install-surface.md` |
| you are choosing a plan-step verb: shared modifiers, plugin verb sugar, the external multi-stage builder, caching, pinned downloads | `references/plan-verbs.md` |
| you need worked plan-step examples, or the `copy:` vs `write:` distinction | `references/plan-verb-examples.md` |
| you are writing `var:`/`${VAR}` substitution, choosing explicit steps, reasoning about execution order or user resolution | `references/substitution-and-order.md` |
| you are editing `charly.yml` fields or the `distro:` package surface | `references/fields-and-package.md` |
| you are declaring a `service:` | `references/service.md` |
| you are declaring volumes, `data`, `port_relay`, port protocols or cache mounts | `references/storage-and-network.md` |
| you are touching security, `secrets`, `env_*`, `secret_*` or `mcp_*` | `references/security-and-secrets.md` |
| you are following a common workflow or the style guide | `references/workflows.md` |
| you are authoring the `shell:` init surface | `references/shell.md` |
| you need cross-references, cross-kind name reuse or related skills | `references/cross-references.md` |
| you are cold-reading this skill | `references/cold-read.md` |
