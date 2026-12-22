## `var:` and `${VAR}` substitution

`var:` is a candy-local map of strings. A candy's `${VAR}` references resolve from it and from
the auto-exports below.

### Auto-exports

`var:` may not shadow these names:

| Name | Value |
|---|---|
| `USER`, `UID`, `GID`, `HOME` | the box's user; on a host, the user charly runs or connects as |
| `ARCH` | BuildKit form: `amd64`, `arm64`, … |
| `BUILD_ARCH` | uname form: `x86_64`, `aarch64`, … |

Use `${ARCH}` where an upstream release names files `amd64`/`arm64`, `${BUILD_ARCH}` where it
names them `x86_64`/`aarch64`.

`command:` text is passed to the shell as written, so `${VAR:-default}` and `$(command)` work
there. A shell does not export `$USER`; use `getent passwd <uid>` inside a command.

`content:` is taken verbatim and is never substituted.

### Validation

- `var:` keys match `^[A-Z_][A-Z0-9_]*$`.
- A key may not collide with an auto-export or with the candy's own `env:` keys.

## Style: explicit steps, no YAML anchors

Write every step and file entry out in full. A YAML anchor that shares `scope:` or `mode:`
makes a reader jump to its definition to understand a step.

## Order

`step:` entries run in the order written. State that one step needs another by writing it
later, and guard each `run:` so a second apply does nothing.

## Who runs a step

| A `run:` step writes | It runs as |
|---|---|
| neither key, or `scope: system` | root |
| `scope: user` | the box's user; on a host, the user charly runs or connects as |
| `run_as: <name>` | that user |

A step never writes both keys (D-VAL-33). `run_as:` takes a plain name, so
`run_as: "${USER}"` does not load. A check takes no `scope:`: without `run_as:` it runs as the
box's user (D-IR-8).

A named user exists before the step that runs as it: the base has it, or an earlier `run:` step
creates it.
