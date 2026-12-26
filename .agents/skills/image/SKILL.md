---
name: image
description: Writing or changing a box in charly.yml, choosing what it starts from, composing
  candies into it, its user, its builders and its platforms, or finding the skill for a
  `charly box` command.
---
# image — writing a box

## When to load

**MUST be invoked** before you write or change a box, and when you look for the skill of a
`charly box` command. What goes into a candy is `/charly-image:layer`; how a box is deployed is
`/charly-core:deploy`.

A **box** is a candy with `from:`. It is a recipe for an artifact that a `pod` runs as a container
or a `vm` boots as a machine; the deployment picks the form, never the box.

## Rules

1. **`from:` makes a candy a box, and nothing else does** (D-CANDY-1). It names one node: a source
   or another box. There is no `box:` or `candy:` wrapper around the body.
2. **A box has every field of a candy**, and content that only this box needs stands on the box.
   `package:` is for a package that is the whole concern. As soon as a file, a service or a name that
   differs between operating systems belongs to it, or a second node needs it, the concern is a candy
   that the box names under `require:` (D-CANDY-2).
3. **The stack has one order**: the `from:` chain, the `require:`d candies, the candies written inside
   the box, the box's own fields (D-CANDY-2). A candy lands after the candies it requires itself.
4. **The document's `default:` never sets a field of a box** (D-DEF-2). A `platform:` there is an
   error. Boxes share a field through the box they start from.
5. **The operating system comes from the source** at the end of the `from:` chain. The source names
   its `os`, and that decides the package manager and the init. Write neither on a box.
6. **Name the box's user with `scope: user`** on a step, never with an account name in `run_as`
   (D-IR-8, D-VAL-33). A `run:` step that says nothing runs as root. A check runs as the box's user.
7. **Every `run:` step has a `guard:`**, `creates` with a path or `unless` with a command, that says
   when its work is already done (D-IR-2).
8. **The candy that has the service provides its endpoint**, and that is the box itself when the
   service stands on the box: `provide: {endpoint: {page: {port: 8080, protocol: http}}}`, with the
   port the service listens on. A box inherits the endpoints of the box it starts from and of the
   candies it requires, and does not write them again. The deployment publishes an endpoint by its
   name on a host port: `publish: {page: {port: 41235}}` (D-PUB-1, `/charly-core:deploy`).
9. **How a machine builds is that machine's local document** (D-STORE-15), never a field of a box:
   how many boxes build at once, and where the build cache is kept.

## The procedure

1. Import each repository the box takes nodes from, in `import:` of the project's root
   `charly.yml`: a namespace, and the reference `'@github.com/<owner>/<name>:<tag>'` with the tag of
   the newest release (D-REF-3). A node of an import is written `<namespace>.<node>`. A name without
   a dot is a node of this project (D-REF-1).
2. Write the box. This one starts from a source of the namespace `arch` and takes a candy of the
   namespace `devtool`. `site` is a candy of this project:

   ```yaml
   web-shell:
     description: An Arch box with an SSH server and the site's tools.
     from: arch.arch-image
     require:
       - devtool.sshd
       - site
     step:
       - run: the user's workspace exists
         command: mkdir -p "$HOME/workspace"
         guard: {creates: "${HOME}/workspace"}
         scope: user
       - check: the SSH server is installed
         command: command -v sshd
   ```

3. Start a second box from the first one when it adds to it. It takes over the first box's content,
   operating system, builders, platforms, tag and user (D-DEF-2). Write `platform`, `tag` or
   `build_with` on the second box only when it shall differ:

   ```yaml
   web-shell-docs:
     description: The web shell with the documentation tools.
     from: web-shell
     require: [docs-tools]
   ```

4. Run `charly box validate`, which checks the whole project, and fix every finding.
5. Run `charly box build web-shell-docs`. The boxes it starts from are built first.
6. Prove it: `charly check box web-shell-docs` runs the box's checks in a disposable container
   (`/charly-check:check`).

### The fields of a box

| Field | What it says |
|---|---|
| `description` | what the box is |
| `from` | the source or box it starts from |
| `require` | the candies it is built from |
| `package`, `file`, `service`, `provide` and the other content fields | content only this box needs, as on a candy (`/charly-image:layer`) |
| `build_with` | the `builder` node for a build-time manager, such as `npm`, `pixi` or `aur`. Write it only when the project has more than one builder for that manager (D-IR-7) |
| `step` | the box's own `run:` and `check:` steps |
| `on` | the deployments its checks run on |
| `tag` | the image tag. When neither the box nor one it starts from has it, a build gives the image its CalVer |
| `entrypoint` | the entrypoint baked into the image. Write it only when something starts the image without charly; a deployment brings its own init |
| `platform` | the target platforms. When neither the box nor one it starts from has it, the box is built for amd64 and arm64 |
| `default` | what a deployment of the box uses where it says nothing itself. It sets nothing on the box |

Before you write a field that is not in this table, read `references/schema-and-design.md`.

### Where a box is published

A box is published as `<image_registry>/<name>:<tag>`. The `image_registry` is in the `default:` of
the project's root `charly.yml` (D-CANDY-10). It is the one value there that concerns boxes:

```yaml
default:
  image_registry: ghcr.io/example
```

Without it, boxes are built and stay local. How to push is in `/charly-build:build`.

### Project directory resolution

`charly box` reads the project of the working directory. `charly -C <directory> box …` runs it as
if it were started in that directory. `--dir` and `CHARLY_PROJECT_DIR` do the same.

### Which skill has the command

| You want to | Load |
|---|---|
| build, push, or understand the cache | `/charly-build:build` |
| read the generated Containerfile, or see how shared layers become intermediate images | `/charly-build:generate`, `/charly-internals:generate-source` |
| see a resolved box | `/charly-build:inspect` |
| list boxes, candies or build targets | `/charly-build:list` |
| understand a validation error | `/charly-build:validate` |
| move references to the newest release | `/charly-build:reconcile` |
| fetch an image into local storage | `/charly-build:pull` |
| scaffold or edit through commands | `/charly-build:new`, `/charly-authoring:authoring` |
| know what the image's labels carry | `/charly-internals:capabilities` |
| write the `vm` that boots a box | `/charly-vm:vms-catalog` |

## When it goes wrong

| Symptom | Cause | The ONE action |
|---|---|---|
| `field not allowed` on a box | DESIGN §16.1 has no such field, or charly does not take it yet | look the field up in the table of DESIGN §16.1. Not there: remove it. There: it is a bug in charly; find its issue in `opencharly/spec`, or file one |
| `names neither a box nor a source of the project` | the name needs its namespace, or the import is missing | write `<namespace>.<node>`, and import its repository |
| a file in the home directory belongs to root | the step, or the `file:` entry of the candy, has no `scope:` | add `scope: user` |
| the box's user is not the one you expected | the operating system decides it | `references/schema-and-design.md`, "The user of a box" |
| a deployment command says the image is not available locally | it reads the image, never the project | build it, or `charly box pull <box>` |

## References

| Load when | File |
|---|---|
| you meet or need a field that is not in the table above, or you need to know which user a box has | `references/schema-and-design.md` |
| you are cold-reading this skill | `references/cold-read.md` |
