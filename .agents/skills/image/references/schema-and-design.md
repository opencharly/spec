# Fields of a box beyond the usual ones

The table in `DESIGN.md` §16.1 lists every field of a box: the fields of a candy, and `from`,
`platform`, `build_with`, `entrypoint`, `tag` and `capture`. `schema/box.cue` (`#Box`) is the schema
charly loads, and it has to follow DESIGN. A field or a form of that table that `charly box validate`
refuses is a bug in charly. `charly migrate` rewrites documents when the schema changes.

## Fields only the schema has: add none

`enabled`, `name`, `env`, `env_file`, `security`, `network`, `init`, `data_image`, `bootc`,
`readiness`, `cmd`, `merge`, `check_level` and `shell`.

Leave one that a box already has. Never write another one, on that box or on a new one: DESIGN has no
such field on a box. When you copy an old box, leave these fields out. If the new box cannot
work without one, stop and file an issue in `opencharly/spec` that names the need.

## The user of a box

This is the account `scope: user` means. The operating system decides it (D-SCH-7):

- The `os` node names a `base_user`: that account. The operating system ships it, as Ubuntu does with
  `ubuntu`, and the box adopts it.
- The `os` node names none: an account called `user`, which charly creates when the image does not
  have it.

A box that starts from another box has that box's user (D-DEF-2).

An account charly creates has uid and gid 1000, also when the image has another account with that
uid.

The account's name depends on the operating system, so a step says `scope: user` and never a name.
In the command of such a step, `$HOME` is the account's home. `charly box inspect <box>` prints the
account.

A box cannot change this account: no field of a box names it. Remove `uid`, `gid`, `user_policy` and
a `user` with a single name from an old box.

The field `user` is content, as on a candy: the further users the image gets, by name, each with an
optional `uid`, `group` and `shell`:

```yaml
user:
  web: {uid: 200}
```
