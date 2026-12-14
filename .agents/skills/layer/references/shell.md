## Shell Init Surface (`shell:`)

Candies declare per-shell init snippets via the structured `shell:` field:
intrinsic fields apply to every shell, optional sub-blocks named after a
shell allowlist key (`bash` / `zsh` / `fish` / `sh`) override the
intrinsic for that one shell.

```yaml
# charly.yml — generic + override (the canonical shape)
direnv:
  candy:
    shell:
      init: |
        # Applies to bash, zsh, sh — ${SHELL_NAME} substituted at install time.
        eval "$(direnv hook ${SHELL_NAME})"
      fish:
        init: |
          # Different syntax — explicit override.
          direnv hook fish | source

# Pure per-shell form
direnv:
  candy:
    shell:
      bash: { init: 'eval "$(direnv hook bash)"' }
      zsh:  { init: 'eval "$(direnv hook zsh)"' }
      fish: { init: 'direnv hook fish | source' }

# PATH contributions (rendered with shell-appropriate syntax —
# fish_add_path for fish, export PATH= for bash/zsh/sh).
pixi:
  candy:
    shell:
      path_append:
        - "~/.pixi/bin"
```

**Selection rule** — applied per (target, shell) at install time:
1. If `shell.<shell>.init` exists, use it verbatim.
2. Otherwise, `shell.init` with `${SHELL_NAME}` substituted.
3. Otherwise, the candy contributes nothing for that shell.

**Where snippets land** — destination is target-aware:

| Shell | Container image (`charly box build`) | `target: local` host / `target: vm` guest |
|---|---|---|
| bash | `/etc/profile.d/charly-<layer>-bash.sh` | managed-block in `~/.bashrc` |
| zsh  | `/etc/profile.d/charly-<layer>-zsh.sh`  | managed-block in `~/.zshrc`  |
| sh   | `/etc/profile.d/charly-<layer>-sh.sh`   | managed-block in `~/.profile` |
| fish | `/etc/fish/conf.d/charly-<layer>.fish`  | `~/.config/fish/conf.d/charly-<layer>.fish` |

Bash/zsh/sh on host targets use a per-candy fence pair so multiple
candies coexist in one rc file:

```
# opencharly:begin <layer> (managed by charly; do not edit inside this block)
<body>
# opencharly:end <layer>
```

`charly deploy del` strips just the candy's fence pair from the rc file
(without touching unrelated content). Fish always uses a per-candy
drop-in file (`conf.d/` is auto-sourced — no fence needed).

**Cross-environment behaviour** — declaring all four shells in one
candy covers the full cartesian product `{distros} × {host shells}`.
The runtime `command -v <shell>` probe at `target: local` / `target: vm`
deploy time skips snippets for shells that aren't installed on the
target — same precedent as how `aur:` skips on non-Arch.

**Field reference (intrinsic body OR per-shell sub-block):**

| Field | Type | Purpose |
|---|---|---|
| `init` | string (block scalar) | Snippet body. Required when the block is present. |
| `path_append` | `[]string` | PATH entries; rendered with shell-appropriate syntax. `~/`-prefix expands at install time. |
| `path` | string | Override destination file. `..`-traversal is rejected at validate time. |
| `priority` | int | Optional load order across candies contributing to the same shell. Default 50. |

**OCI label round-trip:** the merged shell config is baked into
`ai.opencharly.shell` at `charly box build` time and parsed back via
`ExtractMetadata` at deploy. `charly.yml` `shell:` overlays merge by
id (same replace/skip/append semantics as `step:` entries).

**Migration:** `charly migrate` converts any non-canonical `shell:` shape to the
current schema in one idempotent pass — see `/charly-build:migrate`.

---
