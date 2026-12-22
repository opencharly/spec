# Sharing one host resource between deployments

Some resources serve one deployment at a time, such as a GPU passed through to a VM. A **token** is
the name the host's owner gives such a resource, `nvidia-gpu` for example. Deployments that write the
same token are arbitrated against each other; how each reaches the device does not matter.

## The three fields

| Field | Written by | Meaning |
|---|---|---|
| `preemptible: [<token>]` | a holder | it occupies the token and may be stopped for a claimant |
| `requires_exclusive: [<token>]` | a claimant, usually a VM | it needs the resource alone |
| `requires_shared: [<token>]` | a claimant, usually a pod | it shares the resource with every other shared claim |

Each is a line in the deployment's body, like `disposable:`. A holder is started again after every
claim, with one exception that its owner chose: `restore: on-success` leaves it stopped after a failed
claim, for inspection.

- **A pod that uses a GPU writes `requires_shared`.** Many pods can use one card, and an exclusive
  claim would stop all of them.
- **`preemptible` and `disposable` say nothing about each other.** Stopping keeps the disk and the
  definition; destroying does not. A test holder may be both.

## What happens at a claim

1. The arbiter finds the running `preemptible` holders of the token. An exclusive claim also stops
   the running pods that share it.
2. It writes a lease, then stops them and waits until each is down.
3. The claimant starts. When a check bed ends, or the claimant is stopped or destroyed, the
   `preemptible` holders start again, but for that exception. **The pods that shared the token do not.**

**Before an exclusive claim, run `charly preempt status`.** It lists every claimant and its tokens. A
pod that shares yours is stopped and not started again, so rule 6 does not cover it: unless it is
disposable, ask the keeper first, naming the pod. Afterwards start it with `charly start <name>`; the
status does not list it by then.

Any claim is refused while an exclusive claim holds the token. The lease is written before anything is
stopped, so a crash loses no `preemptible` holder: the next claim, or `charly preempt restore`, starts
it.

A token that names a GPU in the `resource:` vocabulary also switches the card's driver, and a VM
gets the device by itself. Both, with the state of a stuck card, are in `/charly-vm:vm`, "GPU
passthrough" and "GPU driver-mode switch".

## When it goes wrong

| Symptom | Cause | The ONE action |
|---|---|---|
| `exclusive resource <token> is already claimed by <claimant>` | A live claim holds it | `charly preempt status`; wait for a live claimant, never stop another session's |
| `charly preempt status` shows `STRANDED` | The claimant is gone and its holders are down | `charly preempt restore <claimant>` |
| `leaving holder … stopped (restore: on-success, claim failed)` | The holder asks for it, and the claim's lease is gone | Inspect, then start the holder yourself: `charly vm start <name>` or `charly start <name>` |
| `could not restore all holders … lease retained` | A holder did not start | Find out why it does not start, then run the restore again |
| `GPU resource <token> is unavailable until a host reboot` | A driver switch left the card stuck | `/charly-vm:vm`, "GPU driver-mode switch"; only a reboot clears it |
| A pod's claim stops the other GPU pods | It writes `requires_exclusive` | Change it to `requires_shared` |
