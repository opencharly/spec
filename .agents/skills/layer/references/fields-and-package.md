## charly.yml Field Reference

| Field | Type | Purpose |
|-------|------|---------|
| `status` | `string` | `working`, `testing`, or `broken`. Default: `testing`. |
| `engine` | `string` | Optional container-engine requirement: `docker` or `podman`. |
| `require` | `[]string` | Candy dependencies. Resolved transitively, topologically sorted. |
| `candy` | `[]string` | Compose other candies into this one (splicing). |
| `env` | `map[string]string` | Container-runtime environment variables. Merged across candies. |
| `path_append` | `[]string` | Paths appended to `$PATH`. Deduplicated. |
| `var` | `map[string]string` | **Build-time** candy-local variables for `${VAR}` substitution. Emitted as `ENV` before the steps. |
| `step` | `[]Step` | The ordered steps, each with one intent key: `run:`, `check:`, `harness_check:` or `harness_run:`. A `check:` is optional (D-VAL-1): a candy without one is proven by the checks of the stacks that compose it. See `references/plan-verbs.md`. |
| `file` | `map[path]File` | What the candy places, by absolute destination path, one effect each. See `references/plan-verbs.md`. |
| `provide: {endpoint: …}` | `{name: {port, transport, protocol, path, host}}` | The candy's **endpoints** (DESIGN D-CAP-8) — the box's guest ports, by name; every box composing the candy inherits them, and they ride into the `ai.opencharly.endpoint` label. A deployment publishes them by name (`publish: {<endpoint>: {port: N \| auto, address}}`, D-PUB-1); a check reaches one by name (D-VERB-8). There is no candy `port:` list. |
| `route` | `{host, port}` | Traefik reverse proxy route. |
| `package` | list | A bare OS package name, a manager locator, or a manager locator with its config. |
| `package_repo` | map | Named repositories, each with a URL and optional key URL. An apt URL names the suite and the component. |
| `os_override` | map | The same content keyed by an OS family or exact OS node. |
| `localpkg` | — | Not a schema field. A candy carrying a `localpkg:` map (format→source-dir) is a hard schema violation (`charly migrate` deletes it). The OS-tracked package install is driven by the embedded build vocabulary's `format.<fmt>.local_pkg:` block (`install_template`/`probe`/`download_template`), which the sdk's localpkg machinery (`sdk/deploykit/localpkg.go`) uses to install the charly package: a PRODUCTION deploy/image DOWNLOADS the published package from the per-distro repo (`download_template`), while the DEV path (`--dev-local-pkg`) builds it via the `charly release-package` plugin (nFPM) from the in-development binary. The `charly` layer installs the binary via a `copy: bin/charly` file entry. |
| `volume` | `[]{name, path}` | Persistent named volumes. |
| `alias` | `[]{name, command}` | Host command aliases. |
| `security` | object | Container security: `privileged`, `cap_add`, `devices`, `security_opt`, `shm_size`, resource caps. |
| `secret` | `[]SecretYAML` | Image-owned container secrets (auto-generated per instance). |
| `hook` | `CandyHook` | Lifecycle hooks: `post_enable` (after `charly config`), `pre_remove` (before `charly remove`). |
| `data` | `[]DataYAML` | Data mappings (`src` → volume `dest`) for volume staging. |
| `env_provide` | `map[string]string` | Env vars injected into OTHER containers when this service is deployed. Template: `{{.ContainerName}}`. |
| `env_require` | `[]EnvDependency` | Plaintext env vars this candy MUST have. Hard error at `charly config` if missing. |
| `env_accept` | `[]EnvDependency` | Plaintext env vars this candy CAN optionally use. Opt-in allowlist for `env_provide` injection. |
| `secret_accept` / `secret_require` | `[]EnvDependency` | Credential-backed env vars. Values live in credential store, never in charly.yml/quadlet. |
| `mcp_provide` / `mcp_require` / `mcp_accept` | various | MCP server discovery analogous to `env_*`. |
| `service` | `map[string]Service` | The services by name — see `references/service.md`. |

Details for the other collections live in the reference that owns each: `references/service.md`, `references/storage-and-network.md`, `references/security-and-secrets.md`.

---

## Package content in the signed schema

Run `charly version` to identify the installed Charly release, then check
that release's published Spec dependency. The shapes below are the CUE
contract, not evidence that an older Charly build, package renderer, or
migration consumes them.

- `package:` is a list. Write a bare OS package name or
  `<manager>:<locator>`. Put settings in that manager's `{name, config}` mapping.
  Do not attach a manager prefix to an OS package merely to select its OS.
  A list names each package once, with or without a config (D-CANDY-2).
- `package_repo:` names each repository. Its fields are `url` and optional
  `gpgkey`, both URLs. There is no field for anything else: what `url` names
  depends on the package manager of the system.

  | Manager | `url` is |
  |---|---|
  | `apt` | the directory of one component: `<base>/dists/<suite>/<component>` |
  | `dnf`, `zypper` | the `baseurl` that a vendor's `.repo` file has inside, never the address of that file |
  | `pacman` | the `Server` |

  An apt address is split at its last `/dists/`: the last part is the component,
  what stands between is the suite. Two components are two entries, each with
  the `gpgkey`. The schema accepts any URL. The renderer (`ospackage.Repository`
  of `sdk`) refuses an apt address without a suite or a component and puts no
  default in its place, so a repository that has no `dists/` directory cannot be
  written here.
- `os_override:` uses the same content shape. Every key that matches the `os` adds
  its content: the OS node's own name, its family, and the names it inherits. Of two
  entries with one name, the most specific stands (D-SRC-2). So a package with another
  name in each family stands under each family, and not in the candy's own `package:`.
  A schema acceptance test does not prove that an installed renderer does this.

This fragment is a candy body, not a complete document or an extra
`candy:` wrapper. It demonstrates shape only.

```yaml
package: [git]
os_override:
  arch:
    package:
      - aur:fixture
      - name: npm:synthetic-fixture
        config: {}
  fedora:
    package_repo:
      tools:
        url: https://example.invalid/repo
        gpgkey: https://example.invalid/key
  debian:
    package_repo:
      nodesource:
        url: https://deb.nodesource.com/node_22.x/dists/nodistro/main
        gpgkey: https://deb.nodesource.com/gpgkey/nodesource-repo.gpg.key
```

Older documents require the owning migration. Do not rename the old repository
or options block in place, guess a manager from the machine running Charly, or
drop metadata the target cannot represent. See the
[whole-project preflight](https://github.com/opencharly/plugin-migrate/issues/84)
and [legacy locator migration](https://github.com/opencharly/plugin-migrate/issues/91)
for tracked limits. If the installed release does not include the owning
migration, leave the source unchanged until a release provides it; do not
manually strip OS-manager prefixes or discard repository metadata. Use `charly box validate` on the installed release, or the [Spec release's CUE gates](https://github.com/opencharly/spec/blob/main/AGENTS.md#build--validate--test)
to check shape; require a build and deploy fixture for runtime claims.

---
