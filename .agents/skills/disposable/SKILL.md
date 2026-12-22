---
name: disposable
description: |-
  `disposable: true` is the one authorization to destroy and rebuild a deployment without asking. Load before an unattended `charly update`, a live run on a rebuildable target, writing `disposable:`, `ephemeral:`, `lifecycle:`, `preemptible:`, `requires_exclusive:` or `requires_shared:`, and before code that asks whether a target may be destroyed.
---

# disposable — may I destroy this target on my own?

## When to load

Before you destroy, rebuild or stop a deployment without asking, and before you write or read one of
the fields that decide it.

## Rules that never bend

1. **Only `disposable: true` or `ephemeral:` on the deployment authorizes an unattended destroy or
   rebuild.** A name, a `lifecycle:` word or a test host does not, and the keeper's yes covers the one
   rebuild it was asked for. Others may use the host, and only the deployment's owner knows what is
   safe to lose.
2. **The flag belongs to one deployment**, never to its box, its VM entity or its other instances.
   Read it on the entry you are about to touch.
3. **`ephemeral: {ttl: <duration>}` says the deployment must be gone when its time to live ends**, so
   it is disposable too. `ttl` is required and is the only field. Nothing else implies `disposable`,
   and `disposable` implies nothing.
4. **`lifecycle:` is information for people.** No code and no session decides anything by it.
5. **`charly update` never refuses.** On a target that is not disposable it prints a note and goes
   on, so reading the flag first is your duty, not the command's.
6. **Stopping a declared `preemptible` holder needs no permission**, because the arbiter starts it
   again, unless its owner chose otherwise. That never extends to destroying it, or to stopping a
   deployment that is neither `preemptible` nor disposable (`references/arbitration.md`).
7. **Code asks `Deploy.IsDisposable()`** (`spec/charly_methods.go`), never a field, a kind or a
   lifecycle word.

## The procedure

1. **Find the entry** of the deployment in the project's `charly.yml`, and in the host's own document
   (`charly deploy show` prints it, `charly deploy path` says where it is). `disposable: true` or
   `ephemeral:` in either one authorizes.
2. **Decide**:

   | The entry has | Unattended destroy or rebuild |
   |---|---|
   | `disposable: true` | yes |
   | `ephemeral: {ttl: …}` | yes |
   | only `lifecycle:`, only `preemptible:`, or nothing | no: ask the keeper, naming the deployment |

3. **Rebuild through its owner's command**: `charly update <name>`, with `-i <instance>` for one
   instance, or `charly check run <bed>` for a bed. `charly update --help` lists the flags.
4. **Opt your own deployment in** when it holds nothing worth keeping. Another's is its owner's to
   mark, never yours to unlock a rebuild. Use `charly deploy add <name> <box>
   --disposable`, or this line in the deployment's body in the project document:

   ```yaml
   disposable: true
   ```

5. **Let a deployment end by itself** with a time to live, in its body. It works on a kind whose
   plugin supports it, such as `vm`; validation refuses it on any other, naming the deployment:

   ```yaml
   ephemeral:
       ttl: 30m
   ```

6. **Prove a change on it** as `/charly-check:check` says for its change class. Runs on a target that
   still carries old code are free and never count as the acceptance run.

## When it goes wrong

| Symptom | Cause | The ONE action |
|---|---|---|
| `Note: "<name>" is not marked disposable: true …` | The target is not disposable, and the rebuild goes on | Let the rebuild finish. If you ran it unattended without permission, tell the keeper what was rebuilt, and read the flag first next time |
| `target=<kind> with ephemeral is not yet supported` | The kind's plugin does not run a time to live | Use `disposable: true` and remove the deployment yourself: `charly deploy del <name>` |
| Validation refuses `ephemeral:` | It has no `ttl`, or another field beside it | Write `ttl` alone, a duration such as `30m` or `2h` |
| `contains reserved infix "-eph-"` | The name looks like that of an ephemeral instance | Choose another name |
| `exclusive resource <token> is already claimed by …` | Another claimant holds it | `references/arbitration.md` |

## References

- `references/arbitration.md` — rule 6, and before you write `preemptible:`, `requires_exclusive:`
  or `requires_shared:`, or when a claim is refused or a holder stays stopped.
