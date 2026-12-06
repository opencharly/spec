---
name: layer
description: Candy authoring, charly.yml, plan steps, pixi.toml, package.json, Cargo.toml,
  or any file under candy/. The authoritative reference for the plan-step verb catalog
  (`run:`/`check:` steps), `var:` substitution, execution order, and per-verb validation.
---

# Layer - Layer Authoring

## Overview

A **candy** is a directory under `candy/<name>/` that installs a single concern. Candies are the building blocks of container images in opencharly. Each candy is a **compact name-first node**: the top-level key is the candy NAME, under it a single `candy:` kind key holds the **FULL body** — the scalar fields (`version`, `description`, `status`, …), every collection (`package`, `env`, `service`, `volume`, …) inline, and the operational steps as an ordered list under `plan:` — all in a single `charly.yml` file.

There is **one YAML file per candy** for install logic — no separate shell task files. Everything an author needs to install flows through the `run:` steps in the `plan:` list and auto-detected package manifests (`pixi.toml`, `package.json`, `Cargo.toml`).

**Layer vs image — ONE `candy:` kind (MUST).** There is exactly one entity kind,
`candy:`; there is **no `box:` KIND**. A `candy:` node carrying neither `base:`
nor `from:` is a **LAYER fragment** (this skill). A `candy:` node carrying `base:`
(an external base distro / OCI ref) **or** `from:` (a builder ref) is a full
**IMAGE** — author it per `/charly-image:image`. The loader routes a `candy:`
node to `uf.Box` (image) or `uf.Candy` (layer) purely on `base:`/`from:` presence;
`candy/<name>/` and `box/<name>/` remain the two discovery directories, and a
layer-named and image-named entity may coexist (distinct `uf.Candy` vs `uf.Box`
maps). The `charly box` COMMAND family is UNCHANGED — only the YAML `box:` KIND
keyword was removed.

**`description:` and `plan:` can be PROJECTED, not just stored.** They are not inert
metadata: `charly docs generate` renders both into a per-candy reference page, so in a
project that publishes a documentation site a candy's prose is published prose. Whether
that matters to you depends on the project — a candy in a project that generates no site
carries no such obligation, and editing its `description:` is exactly the one-line change
it looks like.

In THIS repository it does matter: the per-candy pages are published on opencharly.ai
from the `docs` submodule, so editing either field re-projects that candy's page and the
change is only half-landed until the regenerated page is committed too. Treat a
`description:` fix here as a multi-repo change rather than a one-liner. The projection
model is `/charly-build:docs`; the landing order is `/charly-internals:git-workflow` B6.

## A candy's files live in the candy's own directory

A charly.yml's relative file references (`copy:` / `write:` step paths, `data.src`, install-file
probes like `pixi.toml` / `package.json`, service-file globs) resolve against **the directory
containing charly.yml**. There is no field for pointing a candy somewhere else, and the
resolution is not configurable.

The boundary is enforced, not merely conventional: a `copy:` source containing `..` is rejected
at validate time (`copy: "../../x" may not contain .. (no traversal)`), so a candy cannot reach a
sibling directory, a parent, or another submodule. Keep a candy's supporting files beside its
charly.yml.

When a candy genuinely needs content that lives outside its own directory — a sibling submodule's
source tree, a large upstream artifact — fetch it at build time with a `download:` step or a
`command:` clone rather than looking for a path escape. Worked example: `/charly-tools:docs-site`
clones the published `opencharly/docs` repository instead of reaching into the `docs/` submodule
beside it.

## The compact node form (name-first, one kind key)

Every charly.yml is self-describing. A candy flattens to a top-level `<name>:` key (the entity NAME) with EXACTLY ONE kind key — `candy:` — whose value is the COMPLETE body: scalars, every collection (`package`, `env`, `service`, `volume`, …) inline, and the operational steps as an ordered UNNAMED list under `plan:`. A step that needs a stable name for reports/overlays carries an `id:` field. This name-first shape is globally addressable, so candy files stay deploy-mergeable — stack the top-level keys (or concatenate with `---` separators) to form a single file containing many candies. (The only other children an entity may carry are sub-ENTITY members, and only under a deployable kind — see `/charly-core:deploy`; a candy nests no members.)

```yaml
# candy/chrome/charly.yml
chrome:
  candy:
    description: ...
    package: [chromium]
    plan:
      - run: install the chrome managed-policy file
        copy: policies.json
        to: /etc/chromium/policies/managed/policy.json
```

A candy authors no version: its digest addresses its content and its human-readable
coordinate is its repository release (D-CANDY-5).

The runtime parser accepts only this compact form. `charly migrate` converts any legacy candy file — including the former named data/step child-node shape (`<name>-<key>:` collection nodes and per-step child nodes) — to the canonical shape in a single idempotent pass; a former meaningful step-node name becomes that step's `id:`.

The candy + plan-step schema the parser validates against is **CUE-single-source**: the `@go()`-annotated `spec/schema/*.cue` defs (`#Candy`, `#Op`, …) are the sole source for both the Go param structs (generated into `spec/spec` by `charly task cue-gen`) and load-time validation, so adding or changing a candy field is a CUE edit → `charly task cue-gen` → see the `/charly-internals:go` recipe "How to change the charly.yml schema (CUE is the single source of truth)".

## References

| Load when | File |
|---|---|
| you need the command summary | `references/quick-reference.md` |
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

## When to Use This Skill

**MUST be invoked** for any work involving candy authoring, `charly.yml`, plan steps, `var:`, `pixi.toml`, `package.json`, `Cargo.toml`, or any file under `candy/`. Invoke this skill BEFORE reading source code or launching Explore agents.

**Workflow position:** Pre-build. Author candies before adding them to boxes. See `/charly-image:image` (composition), `/charly-build:build` (building), `/charly-build:generate` (emission internals).
