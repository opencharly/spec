# Fields of a box beyond the usual ones

`schema/box.cue` (`#Box`) decides what charly accepts. `DESIGN.md` §16.1 decides what a box is, and
the schema has to follow it. Where the two differ, write what this page says. A box in another form
does not load. `charly migrate` rewrites documents when the schema changes.

## Content: write it on a candy

`package`, `package_repo`, `os_override`, `file`, `service`, `mount`, `path_append`, `var`,
`export`, `need`, `use` and `provide`. DESIGN has them on a box too, but the schema refuses them
there. Write them on a candy and `require:` it.

`capture` is refused everywhere: charly builds no box from a running deployment.

## Two forms: write the schema's

| Field | Write | DESIGN has |
|---|---|---|
| `platform` | `[linux/amd64]` | `[amd64]` |
| `user` | the name of the box's user | users by name, each an account the box creates |
| `alias` | a list of `{name, command}` | a map from name to `{command}` |
| `import` (of the document) | a list of `<namespace>: <repository>` | a map |

## Fields only the schema has: add none

`enabled`, `name`, `uid`, `gid`, `user_policy`, `env`, `env_file`, `security`, `network`, `init`,
`data_image`, `bootc`, `readiness`, `cmd`, `merge`, `check_level` and `shell`.

A box that has one of them keeps it. Never add one, neither to that box nor to a new box: DESIGN has
no such field on a box. When you copy an old box, leave these fields out. If the new box cannot
work without one, stop and file an issue in `opencharly/spec` that names the need.

## user_policy

Which account `scope: user` means. The first line that fits decides:

1. The box writes `user`: that account. charly creates it when the image does not have it.
2. The `os` node names a `base_user`: that account. The operating system ships it, as Ubuntu does
   with `ubuntu`, and the box adopts it.
3. Otherwise: an account called `user`, created the same way.

An account charly creates has uid and gid 1000, also when the image has another account with that
uid. An adopted account keeps its own.

The account's name depends on the operating system, so a step says `scope: user` and never a name.
In the command of such a step, `$HOME` is the account's home. `charly box inspect <box>` prints the
account.

An old box may change this with `user_policy`. `auto` is the order above, `adopt` always takes the
`base_user` and fails without one, and `create` skips line 2.

## What a box does not take over

DESIGN passes `platform` and the account on to every box that starts from a box (D-DEF-2). charly
does not: without its own `platform`, the second box is built for amd64 and arm64, and without its
own `user`, its account is chosen by the list above. So write the same `platform` and `user` on both.

`uid`, `gid` and `user_policy` of an old box are not passed on either. Start a new box from one that
has none of them.
