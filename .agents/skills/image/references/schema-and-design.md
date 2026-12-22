# Fields of a box beyond the usual ones

`DESIGN.md` §16.1 decides what a box is. `schema/box.cue` (`#Box`) is the schema charly loads, and
it has to follow DESIGN. `charly migrate` rewrites documents when the schema changes.

## Content: write it on a candy

`package`, `package_repo`, `os_override`, `file`, `service`, `mount`, `path_append`, `var`,
`export`, `need`, `use` and `provide`. A candy can be used by the next box too, so write them there
and `require:` it.

## Fields only the schema has: add none

`enabled`, `name`, `uid`, `gid`, `user_policy`, `env`, `env_file`, `security`, `network`, `init`,
`data_image`, `bootc`, `readiness`, `cmd`, `merge`, `check_level` and `shell`.

A box that has one of them keeps it. Never add one, neither to that box nor to a new box: DESIGN has
no such field on a box. When you copy an old box, leave these fields out. If the new box cannot
work without one, stop and file an issue in `opencharly/spec` that names the need.

## user_policy and the user of a box

This is the account `scope: user` means. The first line that fits decides:

1. The box writes `user`, or a box it starts from does: that account, and the nearest box wins.
   charly creates it when the image does not have it.
2. The `os` node names a `base_user`: that account. The operating system ships it, as Ubuntu does
   with `ubuntu`, and the box adopts it.
3. Otherwise: an account called `user`, created the same way.

An account charly creates has uid and gid 1000, also when the image has another account with that
uid.

The account's name depends on the operating system, so a step says `scope: user` and never a name.
In the command of such a step, `$HOME` is the account's home. `charly box inspect <box>` prints the
account.

An old box may change this with `user_policy`. `auto` is the order above, `adopt` always takes the
`base_user` and fails without one, and `create` skips line 2. `user`, `uid`, `gid` and `user_policy`
belong together: a box that writes one of them takes none of the others from the box it starts from,
unless it repeats that box's `user`.
