## Common Workflows

### Create a new candy

```bash
charly box new candy my-tool
# Edit candy/my-tool/charly.yml — add packages, deps, env, plan steps
charly box validate
```

### Add system packages

Add a `distro:` section to `charly.yml` keyed by distro name (`distro.fedora`, `distro.debian`, `"debian,ubuntu"` compound, `debian-13` versioned), and/or a top-level `package:` base for cross-distro names. The resolver cascades most-specific-first (packages union, repo/options most-specific-wins). `charly candy add-rpm`/`add-deb`/`add-pac`/`add-aur` append into the right `distro:` section for you.

### Add Python packages

Create `pixi.toml` in the candy directory. **`charly.yml` must depend on `python`, not `pixi`** (the `pixi` candy installs the pixi binary; the `python` candy installs Python via pixi). Never use `pip install`, `conda install`, `pixi global install`, or `uv tool install` inside a `command:` step. Always use `pixi.toml`.

**In-tree Python packages** shipped by a candy live at `candy/<layer-name>/<pkg-name>/<pkg-name>/` with `pyproject.toml` at the distribution root. Internal imports must be relative (`from .app import X`) so the package directory can be renamed without editing every `.py` file.

### Add npm packages

Create `package.json` in the candy directory; `charly.yml` depends on `nodejs`. The build system runs `npm install -g` in a multi-stage build. Do **not** put `npm install -g` inside a `command:` step — `package.json` is the declarative path.

### Add Go packages

Go has no declarative manifest for global installs, so use `command:`:

```yaml
my-go-tool:
  candy:
    require:
      - '@github.com/opencharly/layer-golang'
    env:
      GOPATH: "~/go"
    path_append:
      - "~/go/bin"
    plan:
      - run: install the go tool globally
        command: |
          go install github.com/org/tool/cmd/tool@latest
          go clean -cache
        run_as: "${USER}"
```

For cgo dependencies, add the required `-devel` packages to the `distro:` map (e.g. `distro.fedora.package`). Always `go clean -cache` to shrink the image.

### Add a binary download

```yaml
my-tool:
  candy:
    var:
      TOOL_VERSION: v1.2.3
    plan:
      - run: install the tool release binary
        download: "https://github.com/org/tool/releases/download/${TOOL_VERSION}/tool-linux-${ARCH}.tar.gz"
        extract: tar.gz
        to: /usr/local/bin
        extract_include: [tool]
        run_as: root
```

Use `${ARCH}` (BuildKit-style) if the release URL uses `amd64`/`arm64`; use `${BUILD_ARCH}` if it uses `x86_64`/`aarch64`. If the project only ships x86_64, omit the template and hardcode — don't fake multi-arch.

### Install a wrapper script + make it the default

```yaml
plan:
  - run: create the user's local bin directory
    mkdir: "${HOME}/.local/bin"
    run_as: "${USER}"
  - run: install the wrapper script
    copy: my-wrapper
    to: "${HOME}/.local/bin/my-wrapper"
    mode: "0755"
    run_as: "${USER}"
  - run: make my-tool always go through the wrapper
    link: "${HOME}/.local/bin/my-tool"
    target: my-wrapper
    run_as: "${USER}"
```

### Write a config file inline

Use `write:` — never shell heredoc:

```yaml
plan:
  - run: write the my-app config
    write: /etc/my-app/config.yml
    mode: "0644"
    run_as: root
    content: |
      listen: 0.0.0.0:8080
      log_level: info
      backends:
        - http://localhost:9090
```

### Add a service

Declare a `service:` entry (the unified schema — see "Service Declaration" above). That is the whole step: declaring a service is what SELECTS an init system, so charly adds that init's own candy to the composition automatically and target-aware — `supervisord` for a container image, nothing extra for a machine venue that already has systemd. Do NOT add the init to `require:` by hand; `require:` is target-blind and would drag supervisord onto a systemd venue. The generator renders per-candy entries into supervisord INI fragments assembled into a single `/etc/supervisord.conf` at image build time (or systemd units on systemd-init targets).

---

## Style Guide

- Lowercase-hyphenated names for candies.
- System packages in the `charly.yml` `distro:` map (+ top-level `package:` base) — not in `command:`.
- Python in `pixi.toml`, npm in `package.json`, Rust in `Cargo.toml`. Never `pip install` / `conda install` / `dnf install python3-*`.
- Binary downloads via `download:` verb; use `${ARCH}` or `${BUILD_ARCH}` for multi-arch URL templates.
- Never `dnf clean all` / `pacman -Scc` inside a `command:` — cache mounts handle it.
- Prefer `mkdir:` + `copy:` + `link:` + `write:` over `command:`. Fall back to `command:` only for true escape-hatch logic (git clone + cargo build, complex conditionals, etc.).
- Plan `run:` steps are order-sensitive — put `download:` / `mkdir:` before the `copy:` / `write:` / `command:` that depends on them.
- No YAML anchors: write every step explicitly (same shape for `run_as: root` and `run_as: "${USER}"`).

---
