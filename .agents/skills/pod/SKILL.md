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

### Volumes — the layer declares, the deploy places

A volume's container `path` and its `sharing` are declared by the LAYER (the candy/box
`volume: {path, sharing}`); the deploy node's `volume:` only PLACES a volume the layer declares:

```yaml
app:                                # deploy node
  pod:
    image: app
    volume:
      - name: models                # must be declared by the layer
        type: bind                  # volume | bind | encrypted
        host: /srv/models           # where the bytes live on this machine
```

The local entry never restates the path or the sharing and never adds a volume. `sharing:
exclusive` (the default) is one stored directory per realized deployment, keyed by the deploy
key; `sharing: shared` is ONE store per image box, mounted by every deployment of that box
(`charly-shared-<image-box>-<name>`). A database data directory is always `exclusive`; a cache or
model store is what `shared` is for. Encryption is the local backing choice (`type: encrypted`),
orthogonal to sharing — an encrypted store can be shared.

`<base>/<instance>` is one instance: it gets its OWN exclusive volumes and mounts the box's shared
ones. `charly volume list` marks shared rows `(shared)`; `volume reset --shared` refuses while a
sibling deployment of the box is configured.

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
