# Cold-reader tasks for the vms-catalog skill

## Write a machine from the Ubuntu cloud image, and a guest of it that a test may destroy
**Must:** two nodes; `source` with `kind: cloud_image`, `url`, `distro: ubuntu` and `base_user: ubuntu`; `disposable: true` on the node with `from:`.
**Must not:** `disposable` on the machine; an address with `latest`.

## A Rocky Linux image has the account `rocky`. What tells charly which package manager the guest has?
**Must:** `distro: rocky`, and nothing else; whether candies can install packages depends on the `distro:` words of `charly/charly.yml`.
**Must not:** derive it from `base_user` or the address.

## `charly box validate` is green for a Fedora image with `distro: debian`. Is the machine right?
**Must:** no; charly knows the word and cannot see the image; compare the two by hand.

## The guest runs, but SSH closes every connection. What do you read first?
**Must:** `user-data` on the seed disk, and compare the SSH package and service with the image.
**Must not:** change the firmware or the network first.

## You want a second machine that starts where a prepared one stands
**Must:** a deployment with `from: <machine>:<snapshot>`; the snapshot has to exist.
**Must not:** a `clone` source.
