---
name: pod
description: 'Schema reference for `kind: pod` and deploy entities: charly.yml entry
  shape, tree-position nesting, sidecars, and pod networking. Use the deploy skill
  for verb-level operations.'
---

# `kind: pod` and deploy entities — Schema Reference

This skill is a thin schema pointer. For runtime verbs (`charly deploy add`, `charly deploy del`, `charly update`), see `/charly-core:deploy`.

## What lives in `kind: pod` / a deploy node

A `pod` entity declares a co-scheduled set of containers and the volumes / network / sidecars they share. A deploy node is the **bind site** — its first child key is the substrate kind at the EDGE (`pod:` the default, or `vm:` / `kubernetes:` / `local:`, or `group:` for a targetless member group), carrying `image:` (the box a `pod`/`kubernetes` runs) or `from:` (inherit a same-kind template), plus the runtime knobs (encrypted volumes, tunnels, env, ports).

A host/remote deploy MUST use the `host:` FIELD on a `local:` (or `pod:`) deploy (`local: {from: <template>, host: <user@machine>}`) — there is NO `host:` venue KIND. `group:` here is the targetless deploy group — a set of member resources with no own workload.

### Mounts — the candy declares, the host places

A candy declares each mount point's guest `path` and `lease` (`exclusive` by default), and names a
store in its `default:` only to share it (`references` in the `layer` skill). A pod mounts every
declared mount point; its `mount:` entry only changes what the defaults chose:

```yaml
app:                                # deploy node in the local document
  pod:
    from: app-box
    mount:
      data: {host: /srv/app-data}   # a private store placed elsewhere
      cache: {name: other-cache}    # this deployment's own copy of a shared store
```

A mount without `name` is the deployment's own store, `<deployment>--<key>`, removed with the
deployment; a second instance gets its own. A `name` mount uses a `volume` node, which alone holds
the backing (`bind` by default, `volume`, `encrypted`) and its `host`; a node's `lease` only
tightens, and a `shared` against an `exclusive` mount point is refused (D-VOL-2, D-VOL-6). The local
document is written by `charly deploy add`, `charly config` and `charly migrate`, never by hand
(D-DOC-4).

Schema sources (read these for the canonical truth):

- `plugin-substrate`'s own CUE module (`candy/plugin-substrate/schema/pod.cue`) — `#Pod`, the AUTHORED `kind: pod` body, and `#PodValue`, the closed value def a `pod:` body is gated against. The plugin that serves the kind owns the body (opencharly/spec#304 unit 3) and declares `InputDef: "#PodValue"`, so the host resolves the gate def from the declaration instead of this module's map.
- `spec/schema/substrate_template.cue` → `spec/spec/cue_types_gen.go` (generated) — `#ResolvedPod`, the resolve-to-envelope form the KERNEL reads (the authored body's fields plus the resolved-only `raw`), with `#PodSidecar` (in `schema/pod.cue`) as the sidecar keeper that envelope cites.
- `spec/spec/cue_types_gen.go` (generated) — `Deploy` (the deploy node — the former `charly/deploy.go`'s `FleetNode` is DELETED, K-wave 2) + `DeployConfig`, the deploy entry shape, target discriminator.
- `/charly-core:deploy` — the verb-level skill covering `charly deploy add` / `charly deploy del` / `charly update`.

## Nesting & membership (tree position)

Nesting is expressed by **tree position**, not a `nested:` field: a resource node placed UNDER another resource node deploys INTO it (the migrated `nested:` — e.g. a `vm → pod` tree), and the parent and its nested entries share the pod and the tunnel; each nested entry is a separate quadlet/process inside the same pod namespace. A resource node placed directly under a deploy is instead a sibling member (the migrated `peer:`). There are no authored `nested:` / `peer:` / `target:` / `on:` fields — membership is read from the tree.

## Sidecars

`sidecar:` declares co-running containers with their own env-var routing (`env_accept` / `env_require`). See `/charly-automation:sidecar` for the topic skill.

## Security posture and the workload's user

A pod that injects a CDI device (`devices:`) **cannot** run with `--userns=keep-id` — the injection fails
with `mount_setattr … EPERM`. The workload runs as **container root under `userns=host`**, which in a
rootless pod IS the invoking host user, and it needs no capability at all; `plugin-deploy-pod` DERIVES
that decision from the resolved deploy, so a pod does not declare it. The mechanism, the measured matrix
and the two legal shapes are `/charly-distros:cdi`; the deploy-time consequences (the posture is captured at
`deploy add`, so an entity edit does not move a running unit; `cap_drop` is not yet expressible,
`spec#398`) are `/charly-core:deploy`.

## Cross-references

- Verb-level: `/charly-core:deploy`, `/charly-core:charly-update`, `/charly-core:remove`.
- Sibling kinds: `/charly-image:image`, `/charly-vm:vm`, `/charly-kubernetes:kubernetes`, `/charly-local:local-spec`.
- Topics: `/charly-automation:sidecar`, `/charly-automation:enc`.
