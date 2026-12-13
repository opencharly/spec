## `var:` and `${VAR}` Substitution

`var:` is a candy-local `map[string]string`. Values are emitted as `ENV` before the candy's `run:`/`check:` steps, so every subsequent directive in the candy (including `COPY --chmod=` paths) sees them as shell-resolvable `${VAR}` references.

```yaml
traefik:
  candy:
    var:
      TRAEFIK_VERSION: v3.4.0
    plan:
      - run: install the traefik release binary
        download: "https://github.com/traefik/traefik/releases/download/${TRAEFIK_VERSION}/traefik_${TRAEFIK_VERSION}_linux_${ARCH}.tar.gz"
        extract: tar.gz
        to: /usr/local/bin
        extract_include: [traefik]
        run_as: root
```

### Auto-exports

These names are reserved — `var:` may not shadow them:

| Name | Value | Resolution |
|---|---|---|
| `USER` | image's configured username | Generate-time (from charly.yml resolution) |
| `UID` | numeric user ID | Generate-time |
| `GID` | numeric group ID | Generate-time |
| `HOME` | resolved home directory | Generate-time |
| `ARCH` | BuildKit-style: `amd64` / `arm64` / `ppc64le` / `s390x` | Build-time via `ARG TARGETARCH` + `ENV ARCH=${TARGETARCH}` at candy top |
| `BUILD_ARCH` | uname-style: `x86_64` / `aarch64` / … | Build-time, shell-only (auto-injected inside `command:` and `download:` as `BUILD_ARCH=$(uname -m)`) |

**Why two `ARCH` flavours:** `${ARCH}` is BuildKit form because that's what most upstream release naming uses (traefik, mcp-grafana, cosign, etc.). `${BUILD_ARCH}` is uname form because a handful of projects (pixi, yay, just, typst) use `x86_64`/`aarch64` in their release filenames. Pick whichever matches your URL template — the generator handles both.

### Where substitution applies

`${VAR}` is resolved in every `run:`/`check:` step field **except**:

- `command:` command text — passed verbatim to bash so shell-style `${VAR:-default}`, `$(command)`, and `$NAME` all work the way you'd expect. **But** RUN shells don't have `$USER` exported by default — use `getent passwd <UID>` for user-name discovery inside `command:`, not `$USER`.
- `write: content:` — the file body is verbatim bytes (never substituted, never heredoc'd). If you need the resolved `${USER}` inside a file, use a `command:` step that writes via shell redirect after discovering the name via `getent passwd 1000 | cut -d: -f1`. Canonical worked example: `/charly-coder:sshd`'s sudoers drop-in.

Everything else (paths, URLs, modes, `to`, `target`, `user`, etc.) resolves via the Docker-level ENV mechanism, so BuildKit sees the values and substitutes in COPY/RUN/ENV directives.

**Why `$USER` isn't reliable in `command:`** — the generator resolves `${USER}` in step fields (paths, `run_as:` directive, COPY --chown) at generate time. But `command:` body text is passed through to bash at RUN time, and bash at RUN time doesn't export `$USER` unless the image explicitly set it via an `ENV USER=` directive (which we don't). `getent passwd <UID>` is the robust, fully-generic alternative that works equally under create mode (`user`) and adopt mode (`ubuntu`) — see `/charly-image:image` "user_policy".

### Validation

- `var:` keys must match `^[A-Z_][A-Z0-9_]*$` (standard shell identifier)
- Keys may not collide with auto-exports or with the candy's own `env:` keys
- Unresolved `${VAR}` in non-shell fields (paths, URLs, etc.) errors at `charly box validate`

---

## Style: Explicit Plan Steps, No YAML Anchors

Every `run:` step — root or user — must be written out in full. Do **not** use YAML anchors (`&name`, `<<: *name`) to share `run_as:` / `mode:` across steps. The YAML decoder (`go.yaml.in/yaml/v4`) parses anchors correctly, but the repo convention is that every `charly.yml` plan step reads end-to-end without indirection.

```yaml
# Style across the repo — root and user steps look identical in shape:
plan:
  - run: create the traefik config directory
    mkdir: /etc/traefik
    run_as: root
    mode: "0755"

  - run: create the user's local bin directory
    mkdir: "${HOME}/.local/bin"
    run_as: "${USER}"

  - run: install the chrome wrapper
    copy: chrome-wrapper
    to: "${HOME}/.local/bin/chrome-wrapper"
    mode: "0755"
    run_as: "${USER}"
  - run: install the chrome restart helper
    copy: chrome-restart
    to: "${HOME}/.local/bin/chrome-restart"
    mode: "0755"
    run_as: "${USER}"
```

Why: anchor merges always override the verb (the interesting field), so the DRY saving is 1–2 trivial fields per step at the cost of forcing readers to jump to the anchor definition to understand each step. Adjacent-coalescing in the generator already collapses identical consecutive operations into one Containerfile directive — there is no build-time cost to explicit repetition.

---

## Execution Order

**Plan `run:` steps run in the exact YAML order you wrote them. No reordering, ever.** This is load-bearing: `download` before `copy` that references the downloaded path; `mkdir` before `copy` into that directory; `command useradd` before `command` as that new user.

### Adjacent-coalescing (the only rendering optimisation)

When two or more consecutive `run:` steps share the same verb AND the same resolved `run_as:` AND the verb supports batching, they render into one Containerfile directive instead of N. This is pure output optimisation — the operations still happen in authored sequence, and no step ever moves past a different-verb or different-user step.

| Verb | Coalesces adjacent same-user? | Output |
|---|---|---|
| `mkdir` | Yes | `RUN mkdir -p p1 p2 p3 …` (one RUN; `chmod` grouped by mode) |
| `link` | Yes | `RUN ln -sf t1 l1 && ln -sf t2 l2 …` |
| `setcap` | Yes | `RUN setcap …` chain |
| `copy` | No coalescing needed | Multiple `COPY` directives back-to-back, no RUN between them |
| `write` | No coalescing needed | Same as `copy` but from staged-inline content |
| `download` | No | Each URL gets its own RUN — merging would hide failures |
| `command` | No | Each `command:` maps 1:1 to one RUN — merging arbitrary shell would erase author intent |
| `build` | Singleton | One per candy (auto or explicit) |

**Non-adjacent same-verb steps never coalesce.** `mkdir /a` → `copy foo /a/foo` → `mkdir /b` renders as three directives, not two. Collapsing the two mkdirs would change observable state (the copy would see a different directory layout) and is forbidden.

### `mkdir -p` ancestor registration

When you declare `mkdir: /a/b/c`, the generator also treats `/a` and `/a/b` as "declared" — because Unix `mkdir -p` creates the full path. That means a later `copy` into `/a/b/foo` won't trigger a redundant auto-inserted `mkdir /a/b`. This matches author intent: you wrote one mkdir, you get one mkdir, even if multiple COPYs land under the same tree.

### Parent-directory auto-insertion

The single, tightly-scoped exception to "no implicit inserts": if a `copy:` or `write:` step's destination parent isn't already declared (directly or via ancestor-registration above), the generator prepends a single `RUN mkdir -p <parent>` (as the step's `run_as:`) **immediately before** the COPY — never relocating anything, never merging across other steps. To opt out of auto-insertion for a specific path, declare the parent explicitly with `mkdir:` earlier in the list.

### USER directives

The generator tracks the running USER and emits `USER <value>` only when the next step's resolved user differs. Eight consecutive `${USER}` steps get one `USER 1000` directive followed by eight directives — no redundant switches. Between different-user steps, a `USER` switch happens where author order requires.

---

## User Resolution

The `run_as:` field accepts:

| Value | Emits | COPY `--chown` pair |
|---|---|---|
| `root` / `"0"` / omitted | `USER 0` | — (root is the COPY default) |
| `${USER}` | `USER <numeric UID>` | `<UID>:<GID>` (e.g. `1000:1000`) |
| `<uid>:<gid>` (e.g. `1010:1010`) | `USER <uid>:<gid>` | same |
| bare numeric `<uid>` | `USER <uid>` | `<uid>:<uid>` |
| literal name (`postgres`, `immich`) | `USER <name>` | `<name>:<name>` |

**Why `${USER}` resolves to a numeric UID:** avoids a `/etc/passwd` dependency at the instant the switch happens. Base images create the named user, but numeric always works even if `/etc/passwd` hasn't been read yet by whatever shell the RUN spawns.

**User creation is explicit.** If you reference a literal username, an earlier `command:` step (as root) must `useradd` them. The generator does not auto-create users. Example:

```yaml
plan:
  - run: create the immich service user
    command: |
      useradd -r -u 1010 -g root -s /sbin/nologin immich
      mkdir -p /srv/immich && chown -R immich:root /srv/immich
    run_as: root
  - run: build immich as that user
    command: |
      cd /srv/immich
      pnpm install --frozen-lockfile
      pnpm build
    run_as: immich
```

---
