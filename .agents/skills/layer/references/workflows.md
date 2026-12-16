## Common Workflows

### Create a new candy

```bash
charly box new candy my-tool
# Edit candy/my-tool/charly.yml — add packages, deps, env, files and steps
charly box validate
```

### Add system packages

Use the package keys supported by the installed release. In the signed content schema, declare `package:`, named `package_repo:`, and `os_override:` for an OS family or exact OS node. Check [package content and migration limits](fields-and-package.md#package-content-in-the-signed-schema) before converting existing authoring.

### Add Python packages

Create `pixi.toml` in the candy directory. **`charly.yml` must depend on `python`, not `pixi`** (the `pixi` candy installs the pixi binary; the `python` candy installs Python via pixi). Never use `pip install`, `conda install`, `pixi global install`, or `uv tool install` inside a `command:`. Always use `pixi.toml`.

**In-tree Python packages** shipped by a candy live at `candy/<layer-name>/<pkg-name>/<pkg-name>/` with `pyproject.toml` at the distribution root. Internal imports must be relative (`from .app import X`) so the package directory can be renamed without editing every `.py` file.

### Add npm packages

Create `package.json` in the candy directory; `charly.yml` depends on `nodejs`. The build system runs `npm install -g` in a multi-stage build. Do **not** put `npm install -g` inside a `command:` — `package.json` is the declarative path.

### Add Go packages

This workflow fragment illustrates the wrapped node form accepted by some
releases. It is not an example of the signed candy schema. For that
schema, use the candy body directly, without the `candy:` wrapper. Check
the selected release before copying the rest of the fragment.

Go has no declarative manifest for global installs, so run the install:

```yaml
my-go-tool:
  candy:
    require:
      - '@github.com/opencharly/layer-golang'
    env:
      GOPATH: "~/go"
    path_append:
      - "~/go/bin"
    step:
      - run: install the go tool
        command: |
          go install github.com/org/tool/cmd/tool@latest
          go clean -cache
        guard: {creates: "${HOME}/go/bin/tool"}
        run_as: "${USER}"
```

For cgo dependencies, declare the appropriate development packages in `package:` within the matching OS content.

### Add a release archive

This workflow fragment illustrates the wrapped node form accepted by some
releases. It is not an example of the signed candy schema. For that
schema, use the candy body directly, without the `candy:` wrapper. Check
the selected release before copying the rest of the fragment.

```yaml
my-tool:
  candy:
    var:
      TOOL_VERSION: v1.2.3
    file:
      /usr/local/bin:
        extract:
          url: "https://github.com/org/tool/releases/download/${TOOL_VERSION}/tool-linux-amd64.tar.gz"
          sha256: "sha256:<the release's digest>"
```

### Install a wrapper script and make it the default

```yaml
file:
  "${HOME}/.local/bin/my-wrapper": {copy: my-wrapper, mode: "0755"}
  "${HOME}/.local/bin/my-tool": {link: "${HOME}/.local/bin/my-wrapper"}
```

### Write a config file inline

```yaml
file:
  /etc/my-app/config.yml:
    mode: "0644"
    content: |
      listen: 0.0.0.0:8080
      log_level: info
```

### Add a service

Declare a `service:` entry (the unified schema — see `references/service.md`). That is the whole step: declaring a service is what SELECTS an init system, so charly adds that init's own candy to the composition automatically and target-aware — `supervisord` for a container image, nothing extra for a machine venue that already has systemd. Do NOT add the init to `require:` by hand; `require:` is target-blind and would drag supervisord onto a systemd venue. The generator renders per-candy entries into supervisord INI fragments assembled into a single `/etc/supervisord.conf` at image build time (or systemd units on systemd-init targets).

---

## Style Guide

- Lowercase-hyphenated names for candies.
- System packages in the signed package content for the appropriate OS, not in a `command:`.
- Python in `pixi.toml`, npm in `package.json`, Rust in `Cargo.toml`.
- Files in `file:`; a `command:` is for what no file entry and no package expresses.
- Never `dnf clean all` or `pacman -Scc` in a `command:`: cache mounts handle it.
- Every `run:` carries a `guard:`.

---
