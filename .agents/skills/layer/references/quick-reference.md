## Quick Reference

| Action | Command | Description |
|--------|---------|-------------|
| Scaffold new candy | `charly box new candy <name>` | Create candy directory with starter `charly.yml` (see `/charly-build:new`) |
| Edit a candy field | `charly candy set <name> <dotpath> <value>` | Comment-preserving YAML edit by dot-path |
| Append rpm/deb/pac/aur packages | `charly candy add-rpm <name> <pkg…>` (plus `add-deb`, `add-pac`, `add-aur`) | Idempotent append; auto-upgrades scaffold's null `package:` to a sequence |
| Add a plan step (`run:` / `check:` / agent step) | hand-edit the `plan:` list in `charly.yml`, or `charly candy set <name> <dotpath> <value>` | No dedicated convenience command — append plan steps by hand or via the comment-preserving dot-path setter (and `charly box write` for free-form files). See `/charly-check:check` "Agent Driven Evaluation" |
| Write a free-form file (`pixi.toml`, `root.yml`, …) | `charly box write <rel-path> --content X` | Escape hatch for files the schema setters don't cover; guarded against `..` traversal |
| List all candies | `charly box list candies` | Show available candies from filesystem |
| List services | `charly box list services` | Candies with `service` in charly.yml |
| List volumes | `charly box list volumes` | Candies with `volumes` in charly.yml |
| List aliases | `charly box list aliases` | Candies with `aliases` in charly.yml |
| Validate | `charly box validate` | Check all candies and boxes |

Every editor verb above auto-becomes an MCP tool via Kong reflection (`candy.set`, `candy.add-rpm`, `box.write`, …) so an agent driving `charly mcp serve` can author candies from scratch over RPC without touching the filesystem directly. See `/charly-build:charly-mcp-cmd` "Authoring tools" for the worked end-to-end example, and `/charly-build:new` for the project / box / candy scaffolders that bootstrap the flow.

### Editing charly.yml via the CLI (no hand-edit required)

The `charly candy …` group edits `candy/<name>/charly.yml` through the YAML library's Node API (`go.yaml.in/yaml/v4`), so **comments and key order are preserved** across edits. Unlike unmarshal-then-marshal, nothing gets scrambled when an agent (or a shell script) touches the file:

> The top-level `charly candy` authoring tree is a **COMPILED-IN COMMAND-class plugin** (`candy/plugin-candy`, `command:candy`) that OWNS the entire logic — the `set` / `add-rpm` / `add-deb` / `add-pac` / `add-aur` subcommand grammar AND the comment-preserving `yaml.Node` mutation of `candy/<name>/charly.yml` (`candySet` / `appendCandyPackages` / `candyBodyNode` / `ensureMappingChild` all live IN the plugin, none in core). There is no core candy logic and no HostBuild seam — a plugin editing yaml owns that itself. The ONLY shared pieces are the generic yaml utilities `kit.SetByDotPath` + `kit.MappingChild` (`sdk/kit/yaml.go`), which also back `charly box set` + `charly box scaffold` — ONE copy (C4). Because it is self-contained (no reverse channel), `charly candy` works identically compiled-in OR out-of-process, like `migrate`; the host dispatches the compiled-in placement through `dispatchInProcCommand` → `Invoke(OpRun)` → `runCandyCLI` (which just runs directly). (This is NOT `charly new candy` — a child of `charly new` — which stays a builtin.)

```bash
# Append packages (idempotent; handles scaffold's null `package:` value):
charly candy add-rpm sshd openssh-server openssh-clients
charly candy add-deb sshd openssh-server
charly candy add-pac sshd openssh

# Set any field by dot-path (value is parsed as YAML):
charly candy set sshd env.SSHD_PORT 22
charly candy set sshd service.name sshd
charly candy set sshd port '["22:22"]'
charly candy set sshd require '[build-toolchain]'

# Free-form files (layer scripts, pixi.toml, root.yml, *.service):
charly box write candy/sshd/sshd_config.d/99-charly.conf --content 'X11Forwarding no\n'
charly box cat candy/sshd/sshd_config.d/99-charly.conf
```

Implementation: `candy/plugin-candy/command.go` (the subcommand grammar + the `yaml.Node` mutation of `candy/<name>/charly.yml`) + the shared generic yaml utilities `kit.SetByDotPath` / `kit.MappingChild` in `sdk/kit/yaml.go`. The comment-preservation guarantee is exercised by `sdk/kit/yaml_test.go` (`TestSetByDotPath_ScalarReplacement` — top-of-file and inline comments survive round trips). See `/charly-internals:plugin` for the compiled-in command-plugin model.
