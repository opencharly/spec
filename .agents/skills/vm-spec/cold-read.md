# Cold-reader tasks for the vm-spec skill

## A `cloud_image` source needs one more field. Which files change, in which order?
**Must:** `schema/vm.cue` in `spec`; the hand-written `VmSource` in `spec/union_types.go`; `charly task cue-gen`; the readers after the release.
**Must not:** an edit of `spec/cue_types_gen.go`.

## A new top-level field of a `vm:` node validates and has no effect. Why?
**Must:** it is missing in `#ResolvedVm`, the envelope every other repository reads.

## Which account does `charly vm ssh` use for a cloud image with `base_user: ubuntu` and no `ssh.user`?
**Must:** `ubuntu`.
