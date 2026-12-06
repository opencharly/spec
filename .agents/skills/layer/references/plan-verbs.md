## Plan Step Verb Catalog

Every state-change step is an entry in the candy's ordered `plan:` list carrying `run: <prose>` plus **at most one verb-position key** and optional sibling modifiers. The verb key is either one of the builtin install verbs below or the generic plugin-verb sugar `<word>: <input>` (see "Plugin verb steps"). The verb's value is the primary argument (scalar shorthand) or the verb's full input map. An optional `id:` names the step for reports and overlay merging. `charly box validate` rejects `run:` steps with zero verbs or multiple verbs. (A candy's `plan:` also holds `check:` probe steps and `agent-run:` / `agent-check:` agent steps — see `/charly-check:check` for their verb surface.)

| Verb | Value | Required modifiers | Optional modifiers | Purpose |
|---|---|---|---|---|
| `command:` | shell command (multi-line OK) | — | `run_as`, `comment` | Arbitrary shell — last-resort escape hatch |
| `mkdir:` | directory path | — | `run_as`, `mode`, `comment` | Create directory (`mkdir -p`; coalesces with adjacent) |
| `copy:` | source relative to layer dir | `to:` | `run_as`, `mode`, `comment` | `COPY --from=<layer-stage> --chmod= [--chown=]` — no RUN |
| `write:` | destination path | `content:` | `run_as`, `mode`, `comment` | Write inline content — staged + COPY, no shell heredoc |
| `config:` | destination path | `content:` | `run_as`, `mode`, `comment`, `validate` | Config-file generator: renders `content:` with `${VAR}` substitution (candy `var:` + auto-exports) at GENERATE time, staged content-addressed + COPY (no shell, no heredoc); unresolved refs are a validate error. `validate: <egress-kind>` gates the rendered bytes through the egress CUE schema set (e.g. `crabbox-yaml`). Unlike `write:`, the body IS substituted — that is the verb's point. |
| `link:` | symlink path (where the link lives) | `target:` | `run_as`, `comment` | `ln -sf <target> <link>` (coalesces with adjacent) |
| `download:` | URL | — (`to:` unless `extract: sh`) | `run_as`, `extract`, `to`, `extract_include`, `strip_components`, `mode`, `env`, `comment` | `curl` + optional extract (`tar.gz`/`tar.xz`/`tar.zst`/`zip`/`none`/`sh`). **The destination is created before extraction** — `mkdir -p <to>` for tar/zip, `mkdir -p $(dirname <to>)` for `extract: none` — so a candy may download straight into a directory that does not exist yet, exactly like `copy:` (which auto-creates parents). `strip_components: N` emits `tar --strip-components=N` for tar.* — drops leading path segments so tarballs that nest under a top-level arch/version dir (Go, Rust, Node binary releases) land files directly at `to:`. See `/charly-coder:uv` for the canonical uv-x86_64-unknown-linux-gnu/uv → /usr/local/bin/uv example. |
| `setcap:` | file path | — | `run_as` (implicit root), `caps`, `comment` | File capabilities (`setcap -r` strip if `caps` empty) |
| `build:` | `"all"` | — | `run_as` (default `${USER}`), `comment` | Run every builder the candy needs (pixi/npm/cargo/aur/mise) at this point (instead of end-of-candy) |

### Shared modifiers

| Modifier | Applies to | Default | Purpose |
|---|---|---|---|
| `run_as` | all verbs | `root` | `root` / `${USER}` / literal username / `<uid>:<gid>` |
| `mode` | `mkdir`, `copy`, `write`, `download` | type-specific (`0755`/`0644`) | Octal permissions |
| `to` | `copy`, `download` | — | Destination in container |
| `target` | `link` | — | What the symlink points to |
| `content` | `write` | — | Inline file body (YAML block scalar) |
| `extract` | `download` | `none` | Archive format — `tar.gz` / `tar.xz` / `tar.zst` / `zip` / `none` / `sh` |
| `extract_include` | `download` | — | Extract only these paths (archive formats) |
| `env` | `download` | — | Env vars for install scripts (`sh` extract) |
| `caps` | `setcap` | empty (= strip) | Capability spec (e.g. `cap_setuid=ep`) |
| `cache` | `command`, `download` | — | List of absolute BuildKit cache-mount paths for this step's RUN. Ownership follows `run_as:` (root → shared/locked, non-root → uid/gid-owned). Persists heavy downloads/build artifacts across builds the SAME way package caches do — surviving an upstream layer cache-miss. The cache-USE logic (sentinel guards, copy-into-place) lives in the step body; charly only mounts the cache. See "Caching downloads" below. |
| `comment` | all | — | Emitted as a Containerfile comment above the step |

### Plugin verb steps (`<word>: <input>` sugar)

A `run:` step can carry `<word>: <input>` for ANY plugin verb instead of a built-in install verb — it dispatches to the reserved word's `Provider`. A map value is the plugin's input verbatim; a scalar value is shorthand for `{<primary>: value}` (each verb declares its primary field — `file`→`file`, `command`→`command`, `http`→`http`, the live probe verbs→`method`). The parse-time desugar rewrites the sugar into the internal `plugin`/`plugin_input` pair — authoring `plugin:` or `plugin_input:` directly in a step is a HARD LOAD ERROR (`run: charly migrate`); they exist only on the wire/label form. In the BUILD context the step EXECUTES at image-build time to emit its Containerfile fragment, served PLACEMENT-AGNOSTICALLY: the SAME plugin works whether it is compiled into `charly` (a builtin) OR loaded from an out-of-tree candy (an EXTERNAL plugin, host-built + connected during generation). A builtin renders an act shell `RUN` in-proc; an external returns a Containerfile fragment over go-plugin gRPC, spliced verbatim (egress-validated). See `/charly-internals:plugin` (placement) + `/charly-build:generate` (the build-time emit).

### External multi-stage builder (`external_builder:`)

A candy may set `external_builder: <word>` — the reserved word of an OUT-OF-TREE builder plugin (an external `ClassBuilder` provider, `builder:<word>`) — to contribute a multi-stage build at IMAGE BUILD. The generator resolves the word, `Invoke(OpResolve)`s the provider, and splices the returned reply: its `FROM…AS` stage PRE-main-FROM and its `COPY --from=<stage>` artifacts POST-main-FROM. This is the build-time BUILDER leg, the multi-stage counterpart of a `run:` step's `plugin:` verb. A built-in builder (pixi/cargo/npm/aur) is selected by detection files (`pixi.toml`, `Cargo.toml`, `package.json`, `aur:`), NOT this field. A candy whose only content is `external_builder:` is valid (it ships no install files). See `/charly-internals:plugin` (placement) + `/charly-build:generate` (the build-time emit).

### Caching downloads (`download:` auto-caches; `cache:` for heavy installers)

Every `download:` step is **content-addressed cached automatically**: the file
is fetched ONCE into the shared `/tmp/downloads` BuildKit cache mount (keyed by
the URL's sha256), reused across builds, and integrity-safe (curl writes
`<hash>.part`, atomically renamed only on success — a partial/corrupt download,
e.g. from a flaky CDN, is never reused). No author action needed; prefer
`download:` over a hand-rolled `command: curl …`.

For a `command:` step that downloads/builds via its own tool (an SDK installer, a
source build) and so can't use `download:`, declare a `cache:` mount and route
the tool's downloads into it. Canonical worked example — caching a large language
toolchain so an upstream base cache-miss doesn't re-download ~1.5GB from the
vendor's CDN:

```yaml
plan:
  - run: cache and install the language toolchain
    id: toolchain-cache
    command: |
      SDK_CACHE=/var/cache/charly-toolchain
      if [ ! -f "${SDK_CACHE}/.charly-toolchain-complete" ]; then
        rm -rf "${SDK_CACHE}"; mkdir -p "${SDK_CACHE}"
        install-toolchain --root="${SDK_CACHE}" "core" "extras"
        touch "${SDK_CACHE}/.charly-toolchain-complete"   # sentinel: only after full success
      fi
      cp -a "${SDK_CACHE}/." /opt/toolchain/   # materialize into the image
    run_as: user
    cache:
      - /var/cache/charly-toolchain               # owned (uid) because run_as: user
```

The sentinel (`.charly-sdk-complete`, written only after a fully-successful install)
guards against a partial/interrupted download populating the cache. AUR builds
get the same treatment via the embedded build vocabulary's `aur` builder (owned `cache_mount`
entries for makepkg `SRCDEST` + yay's clone cache) — see `/charly-build:build`.

### Supply-chain-pinned downloads (`download:` has NO digest)

**`download:` carries no checksum field, so an artifact whose provenance matters belongs in a `run:`
step — and that is the org's established shape, not a workaround.** The verb's fields are `extract`,
`to`, `extract_include`, `strip_components`, `mode`, `env` and `cache`, and the renderer emits
`curl -fL --retry 3 -o …` with no verification. `download:`'s cache is content-ADDRESSED BY URL, not by
the artifact's bytes: it makes a re-fetch cheap and a flaky CDN harmless, and it never tells you that
what arrived is what you pinned. Two different properties, and only the second is supply chain.

So when the artifact IS the supply chain — a released engine, a CLI tarball, an installer — use the
shape `layer-k3s`, `layer-kind`, `layer-nerdctl`, `layer-vscode` and the Strata layer already use:

1. ONE `run:` step that fetches into a `cache:` mount, exactly as the toolchain example above routes its
   downloads;
2. verify `sha256sum -c` against a digest PINNED IN THE CANDY'S `var:` BLOCK — an auditable value in
   the diff, not a re-fetched `SHA256SUMS.txt`;
3. unpack in the SAME layer, so the archive never becomes a resident lower layer;
4. keep a declarative `check:` beside it asserting the INSTALLED artifact, so the proof sits at the
   artifact's boundary and not only inside the shell.

Raising digest support ONTO the verb (`sha256?:` on the step def, verified by the renderer before the
copy, so a mismatch fails the step rather than the following layer) is filed as
`opencharly/spec#397`; when it lands, this section is the reason the field exists.
