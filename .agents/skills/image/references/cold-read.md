# Cold-reader tasks for the image skill

## Write a box that starts from the Arch source of an imported repository and has the SSH server of another one
**Must:** an `import:` entry with a namespace and a tagged reference for each repository; a node with `description:`, `from: arch.arch-image` and `require: [devtool.sshd]`; `charly box validate` before the build.
**Must not:** a `box:` or `candy:` wrapper; `base:`; `distro:` or `build:`.

## One box needs the package `jq`. Five boxes need an SSH server with its configuration
**Must:** `package: [jq]` on the box; the SSH server as a candy under `require:`.
**Must not:** a candy that only holds `jq`; packages of the SSH server on the boxes.

## A step of a box creates `~/workspace`, and the box may be built on Ubuntu or Arch. Who is named, and how?
**Must:** `scope: user` on the step, and a `guard:`; the user's name differs between operating systems.
**Must not:** `run_as: ${USER}`; `run_as: user`.

## Ten boxes of a repository shall build for amd64 only. Where does it go?
**Must:** `platform` on one box that the ten boxes start from.
**Must not:** the document's `default:`; the same line on each of the ten boxes.

## A box shall be reachable on port 8080 of the host
**Must:** the endpoint, with the port the service listens on, in `provide:` of the candy that has the service, which is the box itself when the service stands on the box; the deployment publishes it by name on port 8080.
**Must not:** the host port on the box; the endpoint of a required candy written again on the box.

## You see `bootc: true` on an old box and want to write a similar new one
**Must:** only the schema has `bootc`; do not write it on a new box; the way out is an issue in `opencharly/spec`.
**Must not:** copy the field.

## The boxes of a repository are never published. What is missing?
**Must:** `image_registry` in the document's `default:`.
**Must not:** a `registry:` field on the box.

## A box starts from an Ubuntu source and has a `platform`. A second box starts from it and has a step with `scope: user`
**Must:** the second box repeats nothing; its step runs as `ubuntu`, and it is built for the same platform.
**Must not:** `platform` or a user on the second box.

## An old box has `user: dev`, `uid: 1001` and `user_policy: create`, and needs an extra account `web`
**Must:** the three lines are removed; its `scope: user` steps run as the account the `os` decides; `web` goes in the map `user:`.
**Must not:** `dev` or a uid for the box's own account.
