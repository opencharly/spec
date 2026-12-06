## Service Declaration — unified `service:` schema

A candy declares services via the **unified `service:` list**. One schema covers both distro-packaged systemd units and fully custom entries, rendered to supervisord INI (for container init) or systemd unit files (for bootc images + host deploys) by the init-system's `service_schema` in the embedded build vocabulary.

Every entry has one `name:` plus either a `use_packaged:` reference (reuse a distro-shipped unit) OR a structured custom spec (`exec`, `env`, `restart`, ...). The two forms are mutually exclusive.

### Form 1 — reuse a packaged systemd unit

For services shipped by a distro package (postgresql, nginx, redis, sshd, ...). charly enables the packaged unit with optional drop-in overrides — it never regenerates the unit file. The packaged unit at `/usr/lib/systemd/system/<unit>.service` stays untouched; override config lands at `/etc/systemd/system/<unit>.service.d/charly-<layer>.conf`.

```yaml
postgresql:
  candy:
    service:
      - name: postgresql
        use_packaged: postgresql.service   # distro-shipped unit
        enable: true                        # systemctl enable --now
        scope: system                       # system | user
        overrides:                          # optional — rendered as drop-in
          env:
            PGDATA: /var/lib/postgresql/data
          after: [network-online.target]
```

**The `overrides:` block → a systemd drop-in.** A `use_packaged:` entry may declare an `overrides:` block — `exec` / `env` / `after` — and the override materializes as a systemd DROP-IN on the packaged unit, never a regenerated unit file. On the deploy path, sdk/deploykit's packaged-service compile (`CompileServiceSteps`) renders the drop-in (`OverridesText` / `OverridesPath` on the compiled pack step, emitted through the same init-provider render seam the custom-exec path uses), and the executor writes it to the packaged unit's drop-in directory and daemon-reloads BEFORE `enable --now`. The service starts with the overridden `ExecStart` / env / ordering while the SHIPPED unit stays untouched — e.g. an `exec` override rebinding a server from the packaged loopback default to all interfaces:

```yaml
charly-mcp:
  candy:
    service:
      - name: charly-mcp
        use_packaged: charly-mcp.service   # unit shipped by the charly package
        enable: true
        overrides:                          # systemd drop-in on the packaged unit
          exec: /usr/bin/charly mcp serve --listen 0.0.0.0:18765   # rebind the packaged loopback default
          env:
            CHARLY_PROJECT_DIR: /workspace
          after: [network-online.target]
```

**Supervisord caveat**: `use_packaged:` is a systemd-only concept. On supervisord-targeted images (containers using the default init), packaged entries render a warning and get skipped; either author a custom entry (form 2) or target a systemd image.

### Form 2 — custom service

For services that aren't distro-packaged (ollama, custom daemons, candy-provided binaries). charly renders the spec through the init-system's `service_template` in the embedded build vocabulary — supervisord-init containers get INI fragments, systemd-init containers and bootc/host deploys get `.service` unit files.

```yaml
ollama:
  candy:
    service:
      - name: ollama
        exec: /usr/bin/ollama serve
        env:
          OLLAMA_HOST: "0.0.0.0:11434"
          OLLAMA_KEEP_ALIVE: "-1"
        restart: always                     # no | on-failure | always | unless-stopped
        working_directory: /var/lib/ollama
        user: ollama
        after: [network.target]
        before: [ollama-exporter]
        stdout: journal                     # journal | file:<path> | none
        stop_timeout: "30s"
        scope: system                       # system | user
        enable: true
```

### Mixed entries in one candy

A candy can declare multiple entries mixing both forms. The `sshd` candy is the canonical example: it enables the packaged `sshd.service` for systemd-init scope AND runs a custom wrapper via supervisord.

```yaml
sshd:
  candy:
    service:
      - name: sshd
        use_packaged: sshd.service         # bootc/systemd scope
        enable: true
        scope: system

      - name: sshd                          # name may repeat across forms (different init system renders each)
        exec: /usr/local/bin/sshd-wrapper
        restart: always
        priority: 3
        enable: true
        scope: system
```

### Field reference

| Field | Required | Applies to | Description |
|---|---|---|---|
| `name` | yes | both | Service identifier; passed to `service_template` as `.Name` |
| `use_packaged` | form 1 | packaged | Distro-shipped unit name (e.g., `postgresql.service`); mutually exclusive with `exec` |
| `exec` | form 2 | custom | Command to run (`ExecStart` in systemd, `command` in supervisord) |
| `distro` | no | both | List of distros this entry renders on — a bare name (`debian`) or a versioned tag (`debian:13`). Empty/absent = every distro (the default). The service analogue of a check step's `exclude_distro:` — it scopes an entry to the distros whose packaging actually ships that unit/binary, so ONE candy carries per-distro-DIVERGENT daemons without a `<name>-host` sibling (C4). Filtered at render time in BOTH the build path (supervisord fragments + bootc `system_enable`) and the deploy path (`compileServiceSteps`). Canonical example: `/charly-infrastructure:virtualization` (modular `virtqemud`/`virtnetworkd` on Fedora/Arch vs monolithic `libvirtd` on Debian/Ubuntu). |
| `env` | no | both | Map of env vars; systemd renders as `Environment="K=V"`, supervisord as `environment=K="V",...` |
| `restart` | no | custom | `no` / `on-failure` / `always` / `unless-stopped`; mapped by init-specific template helper |
| `working_directory` | no | custom | `WorkingDirectory=` (systemd) / `directory=` (supervisord) |
| `user` | no | custom | Service runtime user |
| `after` | no | both | List of unit names this service starts after; systemd `After=`, supervisord priority ordering |
| `before` | no | custom | Inverse of `after` |
| `stdout` | no | custom | `journal` / `file:<path>` / `none`; init-specific mapping |
| `stop_timeout` | no | custom | `TimeoutStopSec=` (systemd) / `stopwaitsecs=` (supervisord) |
| `scope` | no | both | `system` (default, `/etc/systemd/system/`) or `user` (`~/.config/systemd/user/`) |
| `enable` | no | both | Whether to `systemctl enable --now` at install time |
| `overrides` | no | packaged | Drop-in modifications: `env`, `after`, `exec` |
| `priority` | no | supervisord-only | Startup priority; translated from `after`/`before` on systemd |

### Init-specific typed fields live in `unit_options.<init>`

A typed lifecycle field is admitted at the top of a `service:` entry only when every init in the build vocabulary honours it; `service:` itself stays init-neutral (D-CANDY-3 — "A candy never names an init system … The init comes from the `os`"). A field exactly one init honours therefore lives under that init's `unit_options:` key, never beside `exec:`. On systemd that is `unit_options: systemd: {Requires: [...], RestartSec: "5s", WatchdogSec: "30s"}`: the keys are the systemd directive names, and the template emits them verbatim, so each key becomes `<Directive>=` in the unit. Supplying any of the three at the top level of `service:` is a validation error naming the field.

### Lifecycle-directive overlay (supervisord-only fields)

Beyond the core `service:` schema above, supervisord-rendered entries accept additional lifecycle fields. Note the YAML keys are SINGULAR where the Go field name is plural: `auto_start`, `start_retry` (Go StartRetries), `start_sec` (Go StartSecs), `stop_signal`, `exit_code` (Go ExitCode), `priority`, `kind: eventlistener` + `event:` (Go Events). See `/charly-infrastructure:supervisord` for the directive table and `/charly-selkies:chrome` for the eventlistener worked example.

### Rendering to init systems

The actual unit text is rendered by the init-system's `service_schema` block in the embedded build vocabulary:

- **Supervisord init** — `service_template` produces `[program:NAME]` INI fragments with `autorestart` / `environment` / etc.; fragments go to `/etc/supervisord.d/<layer>-<name>.conf` and are assembled at container-build time.
- **Systemd init (bootc + host deploys)** — `service_template` produces `[Unit]` / `[Service]` / `[Install]` blocks; the rendered file goes to `/etc/systemd/system/charly-<layer>-<name>.service` (or the user-scope path when `scope: user`). For `use_packaged:` entries, `dropin_template` + `dropin_path_template` produce an override file alongside the packaged unit.

See `/charly-infrastructure:supervisord` for the supervisord ServiceSchemaDef template, `/charly-build:build` for the three-phase template model, and `/charly-local:local-deploy` for how the host target consumes `service:` entries.

### Packaged units in the charly packages — installed, never enabled

The generated charly packages (deb / rpm / archlinux — built by `charly generate-packages`, sdk/packagekit) SHIP systemd units but never enable them: non-autostarting `charly-mcp` units in both scopes (`/usr/lib/systemd/system/charly-mcp.service` and the user-scope `/usr/lib/systemd/user/charly-mcp.service`) plus a system-wide project config at `/etc/charly/charly.yml`. Nothing starts at install time — the units are INSTALLED, NEVER `enable`d; the operator starts on demand (`systemctl start charly-mcp` / `systemctl --user start charly-mcp`). The packaged unit binds loopback only (127.0.0.1) — an `overrides.exec` on a `use_packaged:` entry (above) is the explicit rebind to all interfaces. A package format whose OS has no systemd ships no units.

### Charly-owned start scripts (never upstream install scripts)

Supervisord renders `env:` literally (`environment=K="V"`) — there is NO shell expansion, so a value like `${A:-${B:-default}}` is passed verbatim and the fallback never resolves. When a service needs env fallback chains, runtime `mkdir` on a mounted volume (build-time mkdir is shadowed by the volume mount), or any setup beyond a static env map, the charly-native pattern is to **author a charly-owned start script in the candy via a `write:` step** and point `exec:` at it:

```yaml
service:
  - name: my-daemon
    exec: /opt/my-candy/start-my-daemon.sh   # charly-owned, written below
    priority: 50
plan:
  - run: write the rootless my-daemon start script
    write: /opt/my-candy/start-my-daemon.sh
    mode: "0755"
    content: |
      #!/bin/bash
      set -e
      export MY_VAR="${MY_VAR:-${FALLBACK_VAR:-default}}"
      mkdir -p /data/my-daemon          # runtime mkdir: /data is a mount, build-time mkdir is shadowed
      exec my-daemon
```

The script is charly-owned — written by the candy, never downloaded from an upstream project's install tree. Upstream start scripts are the "half baked install scripts" anti-pattern: they assume root, write to `/etc` at runtime, and drag in a whole script library for what is usually a `mkdir` + env projection + `exec`. If the upstream script is trivial (env fallback + mkdir + exec), express it directly; if it has real logic (wait loops, mirroring), port that logic into the charly-owned script. First consumers: the agentteams candies (`start-minio.sh`, `start-mc-mirror.sh`, `start-tuwunel.sh`, `start-element-web.sh`).

### Worked examples in-tree

- `/charly-infrastructure:postgresql` — canonical `use_packaged:` entry with drop-in overrides
- `/charly-ollama:ollama` — single custom entry (common shape)
- `/charly-hermes:hermes-layer` — custom entry with complex env and ordering
- `/charly-coder:sshd` — mixed (packaged + custom) within one candy
- `/charly-infrastructure:virtualization` — mixed entries + per-entry `distro:` filter: modular virtqemud/virtnetworkd on Fedora/Arch vs monolithic libvirtd on Debian/Ubuntu (canonical polymorphism example)
- `/charly-infrastructure:traefik` — multiple custom entries for a multi-service candy

### Anti-pattern: `<name>-host` / `<name>-pod` sibling candies

Do **NOT** split a polymorphic service into two candies like `myservice` (supervisord variant) + `myservice-host` (systemd variant). The mixed-entries pattern above (same `name:`, one `use_packaged:` entry, one `exec:` entry — init system at deploy time picks) is the supported way to carry both.

If you find yourself reaching for a `-host` suffix on a candy name, reach for a second `service:` entry instead. The same rule applies to `-pod` suffixes for the inverse case (a candy that needs container-only behavior under systemd targets).

`charly box validate` does NOT (yet) statically reject `*-host` / `*-pod` candy names, because some legitimate uses might exist (a candy whose package literally only exists on host distros). The rule lives in the project rulebook "Init-system polymorphism via mixed `service:` entries" (`AGENTS.md`) + this skill + `/charly-infrastructure:supervisord` — agents that load any of those before authoring will see the guidance. Canonical worked examples: `/charly-coder:sshd` (mixed), `/charly-infrastructure:virtualization` (mixed; CANONICAL example), `/charly-infrastructure:postgresql` (use_packaged-only).
