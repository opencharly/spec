---
name: vms-catalog
description: |-
  Writing a virtual machine in charly.yml: choosing where its disk comes from, naming its distro and account, and the deployment that runs it. Load before you write or change a `vm:` node.
---

# vms-catalog — writing a virtual machine

## When to load

Before you write or change a `vm:` node. The commands, snapshots, firmware and display are
`/charly-vm:vm`. The Go types and the schema are `/charly-internals:vm-spec`.

## Rules

1. **Write two nodes: the machine and its deployment.** The machine has `vm: {source: …}` and the
   hardware. The deployment has `vm: {from: <machine>}`: it is the guest that runs. Several
   deployments can share one machine.
2. **`disposable: true` stands on the deployment, never on the machine.** It allows charly to destroy
   that one guest and its disk (`/charly-internals:disposable`).
3. **Write `distro` for a `cloud_image`, `bootstrap`, `container_disk` or `iso` source.** It selects
   the guest's package manager, the name of its SSH package and the name of its SSH service, and for
   an `iso` the form of the installer's answers. charly derives it from nothing else, neither the
   address nor the account name.
4. **Compare `distro` with the image yourself.** charly refuses a word it does not know. It cannot
   know that an address with a Fedora image says `debian`, and such a guest starts without SSH.
5. **Name the account the image ships in `base_user`.** charly adds the SSH key to that account and
   changes nothing else about it. Without `base_user`, name an account in `ssh.user`; charly creates
   it with `sudo` rights. A `cloud_image` with neither has no account to connect as.
6. **Give a published image a `checksum`.** An image that changes behind the same address then fails
   the build instead of starting an unknown guest. `charly vm build` prints the `sha256` of the image.
7. **Candies install packages only in a distro charly can build for.** Those are the `distro:` words
   of `charly/charly.yml` in the `charly` repository, such as `debian` and `arch`. The schema takes
   more words, such as `rocky`: such a guest starts, but a deployment installs no package in it, and
   no error says so.

## The procedure

1. **Choose where the disk comes from** by the table "Which source". Then find the image and its
   account: the publisher's page names both, and the account is often named like the distro. Take an
   address with a date in it, never one that says `latest`.
2. **Write the machine and the deployment:**

   ```yaml
   debian-machine:
     vm:
       source:
         kind: cloud_image
         url: https://cloud.debian.org/images/cloud/trixie/20261217-2695/debian-13-genericcloud-amd64-20261217-2695.qcow2
         checksum:
           type: sha256
           value: 439392024a2d372cd83d32f115196f3eec70436ae98a5d3adbf3f9232b1b4369
         distro: debian
         base_user: debian
       firmware: uefi-insecure
       disk_size: 40G
       ram: 4G
       cpu: 2
       cloud_init:
         package: [jq]

   my-debian:
     vm:
       from: debian-machine
       disposable: true
       description: A Debian machine to try things on.
   ```

   `disk_size` is the size the guest sees. The file on the host grows only as the guest writes.
3. **Validate:** `charly box validate` exits 0.
4. **Build and start.** `--domain` names the deployment, so the commands act on the disposable guest:

   ```sh
   charly vm build debian-machine
   charly vm create debian-machine --domain my-debian
   charly vm ssh my-debian -- cloud-init status --wait
   ```

   The last command ends with `status: done`. It logs in as the account of rule 5. SSH answers some
   seconds after the start. `charly vm ssh my-debian` alone opens a shell.
5. **When SSH does not answer at all,** `charly vm console debian-machine --domain my-debian` shows the
   start of the guest. The packages and services charly asked for are in `user-data` on the seed disk, whose
   path `charly vm build` prints:

   ```sh
   osirrox -indev <path of seed.iso> -extract / seed && cat seed/user-data
   ```
6. **Remove it:** `charly vm destroy debian-machine --domain my-debian --disk`.

### Which source

| The disk comes from | `source.kind` | Its fields |
|---|---|---|
| a cloud image somebody publishes | `cloud_image` | `url`, `distro`, `base_user`, `checksum` |
| a box of this project with `bootc: true` | `bootc` | `box`, optionally `rootfs`, `root_size`, `transport` |
| packages, installed into an empty disk | `bootstrap` | `builder`, `distro`, optionally `package` |
| the installer of an operating system | `iso` | `url`, `distro`, `installer` |
| a disk inside a container image | `container_disk` | `image`, `distro` |
| a machine libvirt has already | `imported` | written by `charly vm import` |

For a guest that starts from a snapshot of another machine, write no source. Write a deployment with
`from: <machine>:<snapshot>`.

Prefer `cloud_image`: it needs no build of its own. DESIGN writes a source as a node of its own, with
an `os` instead of a `distro` (D-SRC-1, D-SRC-2). charly starts no machine from that form:
write the form of this page.

### Less common fields

| You want | Write | More |
|---|---|---|
| the machine to start with the host | `autostart: true` | `/charly-vm:vm` |
| BIOS, or Secure Boot | `firmware: bios` or `uefi-secure` | `/charly-vm:vm`, "BIOS vs UEFI decision matrix" |
| a directory of the host in the guest | `libvirt.devices.filesystems` | `/charly-internals:libvirt-renderer` |
| a display | `libvirt.devices.graphics`, with `listen: {type: socket}` so that a remote viewer needs no tunnel | `/charly-internals:libvirt-renderer` |
| a snapshot other machines start from | `snapshot: [{name: golden}]` | `/charly-vm:vm` |
| no copy of charly in the guest | `cloud_init.charly_install: {strategy: skip}` | `/charly-internals:vm-deploy-target` |

## When it goes wrong

| Symptom | Cause | The ONE action |
|---|---|---|
| `source.distro: must be declared` | rule 3 | add `distro` |
| the guest runs, port 22 accepts and closes the connection at once | often a `distro` that does not fit the image | read `user-data` (step 5) and compare its package and service with the image |
| the guest starts again and again behind the boot menu | the image does not start with this `firmware` | write `firmware: uefi-insecure` |
| cloud-init stops at `Unable to locate package openssh` | the image is Debian or Ubuntu, `distro` says something else | correct `distro` |
| the deployment succeeds, but its packages are missing | rule 7 | use an image of a distro charly can build for |
| a `uefi-secure` machine is refused | Secure Boot needs SMM | add `libvirt: {features: {smm: true}}`, and no `machine: i440fx` |

## References

| Load when | File |
|---|---|
| you are cold-reading this skill | `cold-read.md` |
