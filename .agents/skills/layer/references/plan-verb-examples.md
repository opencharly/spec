### Examples

```yaml
file:
  # a directory
  /etc/traefik/dynamic: {dir: true, mode: "0755"}
  # a file from the candy directory
  /etc/traefik/traefik.yml: {copy: traefik.yml, mode: "0644"}
  # inline text, taken verbatim
  /etc/X11/xorg.conf:
    content: |
      Section "ServerFlags"
        Option "DontVTSwitch" "true"
      EndSection
  # a symlink
  /usr/local/bin/node: {link: /usr/bin/node-24}
  # a pinned archive unpacked into a directory
  /usr/local/bin:
    extract:
      url: "https://github.com/traefik/traefik/releases/download/v3.4.0/traefik_v3.4.0_linux_amd64.tar.gz"
      sha256: "sha256:<the release's digest>"
  # a file capability
  /usr/bin/newuidmap: {copy: newuidmap, mode: "0755", linux_capability: [setuid]}

step:
  - run: build and install bar from source
    command: |
      git clone --depth 1 https://github.com/foo/bar /tmp/src
      cd /tmp/src
      cargo build --release
      install -m 755 target/release/bar /usr/local/bin/bar
      rm -rf /tmp/src
    guard: {creates: /usr/local/bin/bar}

  - check: bar answers
    command: bar --version
    stdout: {contains: bar}
```

### `copy:` and `content:`

`copy:` takes its bytes from a file in the candy directory, `content:` from the manifest. Both
place the bytes without a shell, so `$`, backticks and `EOF` markers need no escaping. A
`command:` that writes a file with a heredoc is a `content:` entry.
