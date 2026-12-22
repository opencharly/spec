# Cold-reader tasks for the image skill

## Write a box that starts from the Arch source of an imported repository and has the SSH server of another one
**Must:** an `import:` entry with a namespace and a tagged reference for each repository; a node with `description:`, `from: arch.arch-image` and `require: [devtool.sshd]`; `charly box validate` before the build.
**Must not:** a `box:` or `candy:` wrapper; `base:`; `distro:` or `build:`.

## A box shall install the package `jq` and place `/etc/motd`. `charly box validate` answers `field not allowed`
**Must:** write both on a candy; name the candy in the box's `require:`.
**Must not:** keep `package:` or `file:` on the box.

## A step of a box creates `~/workspace`, and the box may be built on Ubuntu or Arch. Who is named, and how?
**Must:** `scope: user` on the step; the user's name differs between operating systems.
**Must not:** `run_as: ${USER}`; `run_as: user`.

## Ten boxes of a repository shall build for amd64 only. Where does it go?
**Must:** `platform` on one box that the ten boxes start from.
**Must not:** the document's `default:`; the same line on each of the ten boxes.

## A box shall be reachable on port 8080 of the host
**Must:** a candy provides the endpoint; the deployment publishes it by name.
**Must not:** a port on the box.

## You see `bootc: true` on an old box and want to write a similar new one
**Must:** only the schema has `bootc`; do not write it on a new box; the way out is an issue in `opencharly/spec`.
**Must not:** copy the field.

## The boxes of a repository are never published. What is missing?
**Must:** `image_registry` in the document's `default:`.
**Must not:** a `registry:` field on the box.

## A box writes `user: app` and a `platform`. A second box starts from it and has a step with `scope: user`
**Must:** the second box writes neither; its step runs as `app`, and it is built for the same platform.
**Must not:** repeat `user` or `platform` on the second box.
