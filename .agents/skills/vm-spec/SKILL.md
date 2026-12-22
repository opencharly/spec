---
name: vm-spec
description: |-
  Changing the schema or the Go types of a virtual machine: which repository owns which part, which types are written by hand, and the rules no schema holds. Load before you change a field of a `vm:` node or the code that reads it.
---

# vm-spec — changing what a virtual machine can say

## When to load

Before you add, change or remove a field of a `vm:` node, or change code that reads one. To write a
machine, load `/charly-vm:vms-catalog`.

## Rules

1. **Change the CUE, never the generated Go.** `spec/cue_types_gen.go` comes from `schema/*.cue` by
   `charly task cue-gen` (`/charly-internals:go`).
2. **A new field goes to the owner of its part**, by the table "Who owns what". The plugin cites the contract
   as `schema.#VmSource` and never copies it.
3. **A field a consumer reads stands in `#ResolvedVm` too.** The plugin resolves the authored node
   into that envelope, and every other repository reads only the envelope. A field that is missing
   there is dropped without an error.
4. **A plain field added to `#ResolvedVm` is optional there, and has no default.** Defaults stand in
   the authored `#Vm`. A required field, such as `firmware`, makes `charly vm create` fail when the node
   does not write it.
5. **An account name says nothing about a distro.** `base_user` selects the account. `distro` selects
   the package manager, the SSH package and the SSH service. Code that finds no `distro` where one is
   needed fails; it never guesses.

## The procedure

1. Find the owner in the table "Who owns what". Read the definition and the comments above it.
2. Compare the change with DESIGN: a source is a node of its own there (D-SRC-1), and cores and memory
   are a `need:` of the deployment (the example `deploy-vm`). When DESIGN has a place for the new
   field, build that form instead of extending `#Vm` or `#VmSource` (`/charly-internals:design`).
   When DESIGN has none, DESIGN comes first.
3. Change the CUE at its owner: a top-level field in `#Vm` and in `#ResolvedVm`, a field of a part in
   `spec` alone. Add a test that accepts the new form, and one that refuses a form that goes.
   In `spec`, run `charly task cue-gen`, then `GOWORK=off go test ./...`.
4. After the release of `spec`, move `plugin-substrate` and the readers in `sdk` to it.
5. Prove it with a disposable machine (`/charly-check:check`).

### Who owns what

| Part | Its definition | Repository |
|---|---|---|
| the authored node: `#Vm`, with `machine`, `firmware`, and which fields go together | `candy/plugin-substrate/schema/vm.cue` | `plugin-substrate` |
| the source, network, SSH, cloud-init, snapshot and libvirt parts: `#VmSource`, `#VmNetwork`, `#VmSsh`, `#VmCloudInit`, `#VmSnapshot`, `#LibvirtDomain` | `schema/vm.cue` | `spec` |
| the resolved envelope: `#ResolvedVm` | `schema/vm.cue` | `spec` |
| the distro words, with the package format and SSH service of each | `schema/distro_vocab.cue` | `spec` |
| the check that a source names its `distro` | `candy/plugin-substrate/validate_vm.go` | `plugin-substrate` |
| cloud-init, SSH keys, the domain and the command line of QEMU | `vmshared/` | `sdk` |

`VmSource` and `VmSsh` are written by hand in `spec/union_types.go`: the generator cannot express
their alternatives. A field added to `#VmSource` or `#VmSsh` is added there in the same change.

### Behaviour no schema shows

**Which account `charly vm ssh` uses**, first match: `ssh.user`; `source.base_user`; `root` for a
`bootc` source. Every other source without the first two has no account, and the command fails.

**How the SSH key gets in.** Both ways are on unless `ssh.key_injection` turns one off:

| Source | `smbios` | `cloud_init` |
|---|---|---|
| `bootc` | on | off, because the guest may have no cloud-init |
| every other | on | on |

**What the first start of the guest contains** beside the authored `cloud_init`:
`/charly-internals:cloud-init-renderer`. **How charly itself gets into the guest**
(`charly_install`): `/charly-internals:vm-deploy-target`.

## When it goes wrong

| Symptom | Cause | The ONE action |
|---|---|---|
| `cannot convert non-concrete value` while a machine is created | a plain field of `#ResolvedVm` is required and the node does not write it | make the field optional there |
| a field validates and has no effect | rule 3 | add it to `#ResolvedVm`: the resolver of `plugin-substrate` decodes the node straight into it |
| the generated Go has no such field on `VmSource` | the type is written by hand | add it to `spec/union_types.go` |

## References

| Load when | File |
|---|---|
| you are cold-reading this skill | `cold-read.md` |
