## charly.yml Field Reference

| Field | Type | Purpose |
|-------|------|---------|
| `status` | `string` | `working`, `testing`, or `broken`. Default: `testing`. |
| `engine` | `string` | Optional container-engine requirement: `docker` or `podman`. |
| `require` | `[]string` | Candy dependencies. Resolved transitively, topologically sorted. |
| `candy` | `[]string` | Compose other candies into this one (splicing). |
| `env` | `map[string]string` | Container-runtime environment variables. Merged across candies. |
| `path_append` | `[]string` | Paths appended to `$PATH`. Deduplicated. |
| `var` | `map[string]string` | **Build-time** candy-local variables for `${VAR}` substitution. Emitted as `ENV` before plan steps. |
| `plan` | `[]Step` | The **ordered** operational plan — an UNNAMED list of steps, each carrying ONE intent keyword `run:` (state-change) / `check:` / `agent-run:` / `agent-check:` (probes) / `include: <kind>:<name>` (splice another entity's plan) plus at most one verb-position key and optional modifiers (`id:` names a step). Steps run in authored order. A `check:` step is optional (D-VAL-1): a candy without one is proven by the checks of the stacks that compose it. See `references/plan-verbs.md`. |
| `provide: {endpoint: …}` | `{name: {port, transport, protocol, path, host}}` | The candy's **endpoints** (DESIGN D-CAP-8) — the box's guest ports, by name; every box composing the candy inherits them, and they ride into the `ai.opencharly.endpoint` label. A deployment publishes them by name (`publish: {<endpoint>: {port: N \| auto, address}}`, D-PUB-1); a check reaches one by name (D-VERB-8). There is no candy `port:` list. |
| `route` | `{host, port}` | Traefik reverse proxy route. |
| `package` / `distro` | list / map | The package surface: top-level `package:` base + per-distro/version `distro:` map (bare / versioned / compound keys). Resolved via the most-specific-first cascade (see Package Surface). |
| `localpkg` | — | Not a schema field. A candy carrying a `localpkg:` map (format→source-dir) is a hard schema violation (`charly migrate` deletes it). The OS-tracked package install is driven by the embedded build vocabulary's `format.<fmt>.local_pkg:` block (`install_template`/`probe`/`download_template`), which the sdk's localpkg machinery (`sdk/deploykit/localpkg.go`) uses to install the charly package: a PRODUCTION deploy/image DOWNLOADS the published package from the per-distro repo (`download_template`), while the DEV path (`--dev-local-pkg`) builds it via the `charly generate-packages` plugin (nFPM) from the in-development binary. The `charly` layer installs the binary via a `copy: bin/charly` run step. |
| `volume` | `[]{name, path}` | Persistent named volumes. |
| `alias` | `[]{name, command}` | Host command aliases. |
| `security` | object | Container security: `privileged`, `cap_add`, `devices`, `security_opt`, `shm_size`, resource caps. |
| `port_relay` | `[]int` | Ports needing eth0 → loopback socat relay. Auto-adds `socat` dependency. |
| `secret` | `[]SecretYAML` | Image-owned container secrets (auto-generated per instance). |
| `hook` | `CandyHook` | Lifecycle hooks: `post_enable` (after `charly config`), `pre_remove` (before `charly remove`). |
| `data` | `[]DataYAML` | Data mappings (`src` → volume `dest`) for volume staging. |
| `env_provide` | `map[string]string` | Env vars injected into OTHER containers when this service is deployed. Template: `{{.ContainerName}}`. |
| `env_require` | `[]EnvDependency` | Plaintext env vars this candy MUST have. Hard error at `charly config` if missing. |
| `env_accept` | `[]EnvDependency` | Plaintext env vars this candy CAN optionally use. Opt-in allowlist for `env_provide` injection. |
| `secret_accept` / `secret_require` | `[]EnvDependency` | Credential-backed env vars. Values live in credential store, never in charly.yml/quadlet. |
| `mcp_provide` / `mcp_require` / `mcp_accept` | various | MCP server discovery analogous to `env_*`. |
| `service` | `[]ServiceEntry` | Unified service list — see `references/service.md`. |

Details for the non-step collections live in the reference that owns each: `references/service.md`, `references/storage-and-network.md`, `references/security-and-secrets.md`.

---

## Package Surface — the `distro:` map (single canonical surface)

Packages are declared ONLY under the candy body's `distro:` map, plus an optional
`package:` base list beside it. There is NO `rpm:` / `deb:` / `pac:` package-format
key and NO top-level `debian:13:` / `debian,ubuntu:` tag key — those forms
are not accepted (a stray one is a hard load error pointing at `charly migrate`). The
arch `aur:` sub-block is a build-time MANAGER declaration on that tag, not a format — see AUR below.

```yaml
my-app:
  candy:
    package:               # the always-included BASE — installed on EVERY distro
      - git                #   (cross-distro-valid package names)
    distro:
      fedora:              # bare distro name → applies to every fedora version
        package: [vim, ripgrep]
        copr: [owner/project]
        option: ["--setopt=tsflags=noscripts"]
      arch:
        package: [vim, ripgrep]
      "debian,ubuntu":     # COMPOUND → shared by both (split into one tag each)
        package: [vim, ripgrep]
        repo:              # /etc/apt/sources.list.d/<name>.list + keyring
          - name: myrepo
            url: "https://example.com/repo"
            key: "https://example.com/key.gpg"   # ASCII-armored; gpg --dearmor'd
            suite: stable
            components: main
      ubuntu-24.04:        # VERSIONED (dash form) → overrides for that version only
        repo: [{name: nodesource, url: "...", suite: nodistro, components: main}]
```

### Key forms (all under `distro:`)

| Form | Example | Means |
|---|---|---|
| bare distro | `fedora` / `debian` / `ubuntu` / `arch` | every version of that distro |
| versioned | `debian-13` / `ubuntu-24.04` | that specific version (dash form — robust YAML) |
| compound | `"debian,ubuntu"` / `"debian-13,ubuntu-24.04"` | shared across the listed distros/versions (split into one per distro) |

Each carries the full surface: `package` + `repo` + `copr` + `option` + `exclude`
+ `module` (and `aur` under `arch`). `repo` is the canonical key (singular).

### Resolution is a most-specific-first CASCADE

For an image, the resolver walks the image's `distro:` tag chain — most-specific
first (e.g. `[ubuntu:24.04, ubuntu]` or `[debian:13, debian]`) — plus the
`package:` base list:

- **packages = UNION** across the base + every matching level (deduped). A shared
  package on a broad level plus extras on a specific level accumulate.
- **repo / copr / option / exclude / module = MOST-SPECIFIC matching level wins**
  (a `ubuntu-24.04` repo overrides the bare `ubuntu` repo).

This is what makes per-distro repos DETERMINISTIC: each distro owns its own tag
section, so debian and ubuntu can never race over one shared section: each distro's
tag section is keyed by its own name.
Canonical examples: `/charly-tools:charly` (tailscale `debian`→trixie / `ubuntu`→noble),
`/charly-coder:docker-ce` (per-version repos) and `candy/gh` (compound shared repo).

### The cascade cannot SUBTRACT — express exclusions structurally

Because packages UNION across the chain, you cannot have a specific level REMOVE a
package a broader level added. To keep a package OFF a distro/version, simply
never list it on any level that distro resolves. Worked example: `/charly-coder:dev-tools`
keeps `fastfetch` (absent from Ubuntu's repos) only under `debian` + `fedora` +
`arch` — NOT under `ubuntu` — so the ubuntu cascade never includes it.

### Image distro chains (where the most-specific-first order comes from)

An image declares its chain in `charly.yml` `distro:` (e.g. `[debian:13, debian]`,
`[ubuntu:24.04, ubuntu]`); a `target: vm` deploy synthesizes the SAME chain from
the distro's canonical `version:` in the embedded build vocabulary via `distroTagChain` — so
per-version selection works identically on image builds and VM deploys. fedora /
arch carry only a bare tag (`[fedora]` / `[arch]`) and reach their packages via
the bare-distro tag section. See `/charly-build:build` and `/charly-internals:install-plan`.

### AUR (`distro.arch.aur:`)

AUR packages are compiled by `yay` in the aur builder's stage, in the builder box
the image routes `aur` to. aur is a builder like npm, never a build format: a box's
`build:` lists OS package formats only, and there is no opt-in.

1. **The declaration is scoped like the tag's OS packages.** A `distro.arch.aur:`
   block reaches an image whose tag chain carries `arch` (arch and cachyos images),
   and no other. A multi-distro candy can carry it for Arch consumers, and a Fedora
   consumer never invokes the builder for it. A candy that wants AUR packages on
   another distro declares them under that distro's tag (`distro.fedora.aur:`).
2. **The image routes the builder** (`builder: aur: arch-builder`; the `arch` and
   `cachyos` bases both do). A needed builder that cannot run, because there is no
   definition, no plugin or no route, fails the build naming the candy and the
   builder, never ships the image without the package.

How the packages install is the builder's own declaration (the aur builder declares
pac packages in the candy's own directory). On a distro that serves `pac` through
`local_pkg` (arch, cachyos), pacman installs them and resolves their dependencies.
On any other distro the packages' extracted files are copied in, like npm's payload;
their runtime libraries then come from that distro's own packages, declared under its
tag.

**Canonical form — nested under `distro.arch`** (how the repo's candies author it:
`chrome`, `vscode`, `wl-tools`). The `aur:` block sits beside the regular
`package:` list inside the arch distro section, so ONE candy carries Fedora RPMs
and Arch repo + AUR packages together; the generator picks the section matching
the image's `distro:` tags:

```yaml
chrome:
  candy:
    distro:
      arch:
        package:               # Arch repo (core/extra) packages
          - vulkan-icd-loader
        aur:                   # AUR packages — built by the aur builder the image routes
          package:
            - google-chrome
          option:
            - --nocheck
      fedora:
        package:
          - vulkan-loader
```

The `aur:` block lives ONLY nested under `distro.arch` — there is no top-level
`aur:` (or `pac:`) section; the nested block flattens to the internal `aur`
format section (`charly/layers.go` `derivePackageSectionsFromCalamares`).

The `replace:` mechanism applies to host (`target: local`) deploys; in OCI image builds the candy is applied to a fresh rootfs that never has the conflicting package, so `replace:` is a no-op there.

---
