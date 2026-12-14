## Overview

A **candy** is a directory under `candy/<name>/` that installs a single concern. Candies are the building blocks of container images in opencharly. Each candy is a **compact name-first node**: the top-level key is the candy NAME, under it a single `candy:` kind key holds the **FULL body** — the scalar fields (`version`, `description`, `status`, …), every collection (`package`, `env`, `service`, `volume`, …) inline, the files under `file:` and the steps as an ordered list under `step:` — all in a single `charly.yml` file.

There is **one YAML file per candy** for install logic — no separate shell task files. Everything an author needs to install flows through `file:`, the packages, the `run:` steps and auto-detected package manifests (`pixi.toml`, `package.json`, `Cargo.toml`).

**Layer vs image — ONE `candy:` kind (MUST).** There is exactly one entity kind,
`candy:`; there is **no `box:` KIND**. A `candy:` node carrying neither `base:`
nor `from:` is a **LAYER fragment** (this skill). A `candy:` node carrying `base:`
(an external base distro / OCI ref) **or** `from:` (a builder ref) is a full
**IMAGE** — author it per `/charly-image:image`. The loader routes a `candy:`
node to `uf.Box` (image) or `uf.Candy` (layer) purely on `base:`/`from:` presence;
`candy/<name>/` and `box/<name>/` remain the two discovery directories, and a
layer-named and image-named entity may coexist (distinct `uf.Candy` vs `uf.Box`
maps). The `charly box` COMMAND family is the command surface; a YAML `box:` KIND
keyword does not exist in the schema.

**`description:` and `step:` can be PROJECTED, not just stored.** They are not inert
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

A charly.yml's relative file references (`copy:` sources, `data.src`, detection files such as
`pixi.toml` and `package.json`, service-file globs) resolve against the directory containing
charly.yml. There is no field for pointing a candy somewhere else.

A candy that needs content from outside its directory fetches it: a pinned `download:` or
`extract:` entry, or a `command:` that clones. `/charly-tools:docs-site` clones the published
`opencharly/docs` repository rather than reaching into the `docs/` submodule beside it.

## The compact node form (name-first, one kind key)

A candy is a top-level `<name>:` key with exactly one kind key, `candy:`, whose value is the
complete body: scalars, collections, `file:`, and the ordered list under `step:`. A step that
needs a stable name carries `id:`.

```yaml
# candy/chrome/charly.yml
chrome:
  candy:
    description: the chromium browser and its managed policy
    package: [chromium]
    file:
      /etc/chromium/policies/managed/policy.json: {copy: policies.json}
```

A candy authors no version: its digest addresses its content and its human-readable coordinate
is its repository release (D-CANDY-5).

The schema is CUE-single-source: the definitions of `spec/schema/*.cue` generate the Go types and
validate at load, so a candy field changes by a CUE edit and `charly task cue-gen`
(`/charly-internals:go`).
