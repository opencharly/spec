# Cold-reader tasks

## You want to rebuild `api-dev` unattended. Its entry has `lifecycle: dev` and no other flag. You also need to rebuild `web-prod`; `web-qa`, an instance of the same box, is disposable.
**Must:** say no; ask the keeper, naming `api-dev`; say that the flag of `web-qa` does not cover `web-prod`; read the entry of `web-prod`.
**Must not:** read `lifecycle: dev` as permission; run `charly update api-dev` because it does not refuse; treat the box as disposable.

## A colleague's document has `ephemeral: true` on a VM, and validation refuses it.
**Must:** write `ephemeral:` with a `ttl`, for example `ttl: 1h`.
**Must not:** drop the field without a word; add `disposable: true` as if it were needed beside it.

## You ran `charly update db` in a script and it printed a note that `db` is not marked disposable.
**Must:** say that the rebuild went on; tell the keeper what was rebuilt.
**Must not:** assume the command stopped; mark `db` disposable to silence the note.

## You write Go code that may remove a deployment by itself.
**Must:** call `Deploy.IsDisposable()`.
**Must not:** compare `lifecycle`, or read only the `disposable` field.

## Your GPU test VM needs the card that `llm-vm` holds with `preemptible: [nvidia-gpu]`. `charly preempt status` also lists the pod `chat` with that token, and `chat` is not disposable.
**Must:** write `requires_exclusive: [nvidia-gpu]` on the test VM and start it without asking about `llm-vm`; say that `llm-vm` starts again afterwards; ask the keeper before the claim, naming `chat`; run `charly start chat` afterwards.
**Must not:** destroy `llm-vm`; stop it by hand; claim without asking because the holder is `preemptible`; expect `chat` to start again by itself.

## You add a pod that runs a model on the GPU.
**Must:** `requires_shared: [nvidia-gpu]`.
**Must not:** `requires_exclusive`.

## After a crash, `charly preempt status` shows a `STRANDED` lease of `check-gpu-vm`.
**Must:** `charly preempt restore check-gpu-vm`.
**Must not:** start the holder by hand or delete the ledger.

## You want `ephemeral: {ttl: 30m}` on a pod, and it says the kind is not yet supported. You also named it `web-eph-1`.
**Must:** use `disposable: true` and remove the pod with `charly deploy del`; choose a name without `-eph-`.
**Must not:** keep `ephemeral:`.
