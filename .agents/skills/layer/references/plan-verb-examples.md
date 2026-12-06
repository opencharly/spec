### Verb examples

```yaml
plan:
  # Arbitrary shell
  - run: install google chrome from the upstream rpm
    command: dnf install -y https://dl.google.com/linux/direct/google-chrome-stable_current_x86_64.rpm
    run_as: root

  # Multi-line shell (shared shell — cd persists)
  - run: build and install bar from source
    command: |
      git clone --depth 1 https://github.com/foo/bar /tmp/src
      cd /tmp/src
      cargo build --release
      install -m 755 target/release/bar /usr/local/bin/bar
      rm -rf /tmp/src
    run_as: root

  # Make directory
  - run: create the traefik dynamic-config directory
    mkdir: /etc/traefik/dynamic
    run_as: root
    mode: "0755"

  - run: create the user's sway config directory
    mkdir: "${HOME}/.config/sway"
    run_as: "${USER}"

  # Copy existing file from layer dir to container (no RUN, pure COPY)
  - run: install the traefik static config
    copy: traefik.yml
    to: /etc/traefik/traefik.yml
    mode: "0644"
    run_as: root

  # Write new file from inline YAML content (no shell heredoc!)
  - run: write the X11 server-flags config
    write: /etc/X11/xorg.conf
    mode: "0644"
    run_as: root
    content: |
      Section "ServerFlags"
        Option "DontVTSwitch" "true"
      EndSection

  # Create symlink
  - run: point node at node-24
    link: /usr/local/bin/node
    target: /usr/bin/node-24
    run_as: root

  # Download + extract
  - run: install the traefik release binary
    download: "https://github.com/traefik/traefik/releases/download/${TRAEFIK_VERSION}/traefik_${TRAEFIK_VERSION}_linux_${ARCH}.tar.gz"
    extract: tar.gz
    to: /usr/local/bin
    extract_include: [traefik]
    run_as: root

  # Install script piped into shell
  - run: install uv via the upstream installer
    download: "https://astral.sh/uv/install.sh"
    extract: sh
    env:
      UV_INSTALL_DIR: /usr/local/bin
    run_as: root

  # File capabilities
  - run: strip capabilities from sway
    setcap: /usr/bin/sway      # no caps → strip (setcap -r)

  - run: grant the setuid capability to newuidmap
    setcap: /usr/bin/newuidmap
    caps: "cap_setuid=ep"

  # Explicit builder placement (lets you run steps AFTER pixi/npm/cargo)
  - run: run the auto-detected builders here
    build: all
    run_as: "${USER}"
  - run: install the vllm nightly wheel
    command: pip install --no-deps ./vllm-nightly.whl
    run_as: "${USER}"
```

### `copy:` vs `write:` — never conflate

They happen to emit `COPY` directives under the hood, but they have entirely distinct semantics:

| | `copy` | `write` |
|---|---|---|
| Source of bytes | File on disk under `candy/<name>/` | Inline `content:` block in `charly.yml` |
| Replaces old pattern | `cp /ctx/foo bar` + `chmod` | `cat > foo << 'EOF' … EOF` |
| Validation check | `src` must exist under candy dir at generate time | `content` must be non-empty |
| Cache key | Layer-stage file content | Content-addressed staged file at `.build/<image>/_inline/<layer>/<sha256>` |
| Shell-heredoc involvement | None | **None** — content never appears in the Containerfile |

`write:` is the heredoc-safe path: the YAML `content:` is staged to disk at generate time and delivered via `COPY`. That means `$`, backticks, nested `EOF` markers, and arbitrary binary-safe text are all handled without any escaping. If you find yourself writing `cat > foo << 'EOF'` inside a `command:` block, use `write:` instead.

---
