## Steps and files

A candy states what it places with `file:` and what it runs or checks with `step:`.

### `file:` — what the candy places

`file:` is a map from a destination path, absolute or starting with `${HOME}`, to one entry. An entry has exactly one effect
(D-IR-4):

| Effect | Value | What it places |
|---|---|---|
| `content:` | text | a file holding the text |
| `copy:` | path relative to the candy directory | a copy of that file |
| `dir:` | `true` | a directory |
| `link:` | absolute path | a symlink pointing at it |
| `download:` | `{url, sha256}` | the fetched file |
| `extract:` | `{url, sha256}` | the fetched archive, unpacked into the destination directory |

Beside its effect an entry may carry `mode:`, `scope:` or `owner:`, and `linux_capability:`.
A file is root's, which `scope: system` also says. With `scope: user` it is the box's user's, and
so is every directory created for it. `owner:` names another account instead of `scope:`; the
directories created above such a file, or above root's, are root's (D-IR-8). A file in the user's
home:

```yaml
file:
  "${HOME}/.config/tool/config.toml":
    content: |
      color = true
    scope: user
```

A `download:` or
`extract:` is pinned by `sha256` and fails on other bytes. A downloaded binary states its
`mode:` when it must be executable.

### `step:` — what the candy runs and checks

Each entry has exactly one intent key, whose value is prose:

| Intent | Carries | Meaning |
|---|---|---|
| `run:` | `command:` or `render:`, and `guard:` | changes state at install |
| `check:` | exactly one verb key `<word>: <input>` | observes and asserts |
| `harness_check:` | harness fields | a harness judges |
| `harness_run:` | harness fields | a harness performs |

Every step may carry `id:`, `run_as:` and `timeout:`. A `run:` step may carry `scope:` instead
of `run_as:` (see `references/substitution-and-order.md`).

**`run:`** needs a `guard:`, which declares its idempotence (D-IR-2): `{creates: <path>}` skips
when the path exists, `{unless: <command>}` skips when the command succeeds. `background: true`
keeps the process running.

**`check:`** takes `retry:` (`until`, `attempt`, `interval`), `on:`, `phase:`, `exit_status:` (a
number), `stdout:`, `stderr:`, `expect_non_zero:` and `skip_exit:`. `stdout:` and `stderr:` take a
matcher, exactly one comparison such as `{contains: ok}`. A check without `phase:` observes the built
image when its verb can, and the deployment otherwise. With `on: {node: <deployment>}` it observes
that deployment, so its phase is always `deployment` (D-VERB-7).

A plugin verb's input is the verb's own key: `http: "http://127.0.0.1:8080/health"`, or a map
where the verb takes several fields. See `/charly-check:check` for the check verbs.

### External multi-stage builder (`external_builder:`)

A candy may set `external_builder: <word>`, the word of an out-of-tree builder plugin, to
contribute a multi-stage build at image build. A built-in builder (pixi, cargo, npm, aur) is
selected by its detection file instead (`pixi.toml`, `Cargo.toml`, `package.json`, `aur:`).
