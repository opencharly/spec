## Mount points

```yaml
my-app:
  candy:
    mount:
      data: {path: ~/.myapp}                    # instance state: one store per deployment
      cache: {path: ~/.cache/myapp, lease: shared}
    default:
      mount:
        cache: {name: myapp-cache}              # shared: every deployment mounts this store
```

A candy declares mount points (D-VOL-1): the guest `path` (absolute, or `~/` for the box user's
home), the `lease` a writer takes, `writable`, and `pull:` rows that fill it. `lease` is
`exclusive` by default (one writer, such as a database) and `shared` only for content concurrent
writers keep intact (models, caches). A store is shared by the name the candy's `default:` gives it
(`mount: {<key>: {name: <store>}}`); a mount point with no name gets an implicit store per
deployment, `<deployment>--<key>`. Every declared mount point is mounted. Where a store lives is the
host's: the local document, written by `charly deploy add`, `charly config` and `charly migrate`,
places it, and `bind` under `$CHARLY_DATA_HOME/volume/` is the default (D-VOL-2, D-VOL-3, D-DOC-4).

## port_relay

Ports needing an eth0 → loopback socat relay inside the container. For services that bind only to 127.0.0.1. Auto-adds `socat` dependency and generates a relay service.

```yaml
my-app:
  candy:
    port_relay:
      - 9222
```

Note: the chrome candy uses a dedicated `cdp-proxy` supervisord service instead of `port_relay`, to handle Chrome 146+ Host header validation.

## Port Protocol Annotations

Ports support a protocol prefix that controls tunnel backend scheme and EXPOSE format:

```yaml
my-app:
  candy:
    port:
      - 18789                   # http (default) → tailscale --https, cloudflared http://
      - "https+insecure:3000"   # https+insecure → HTTPS tunnel with self-signed OK
      - tcp:5900                # raw TCP
      - "tls-terminated-tcp:22" # tailscale TLS-terminated-tcp
      - udp:47998               # EXPOSE /udp, not tunneled
      - 9222                    # http (default)
```

Tailscale schemes: `http`, `https`, `https+insecure`, `tcp`, `tls-terminated-tcp`. Cloudflare adds `ssh`, `rdp`, `smb`. HTTPS backends (Traefik with self-signed certs) MUST use `https+insecure` — plain `http` proxying to HTTPS returns 404.

---

## Cache Mounts (used by the generator)

The generator attaches cache mounts automatically based on step context:

| Emission site | Cache path | Options |
|---|---|---|
| `rpm.packages` (dnf install) | `/var/cache/libdnf5` | `sharing=locked` |
| `deb.packages` (apt install) | `/var/cache/apt` + `/var/lib/apt` | `sharing=locked` |
| `pac.packages` + `aur` | `/var/cache/pacman/pkg` | `sharing=locked` |
| `command:` as root | distro-format caches (as above) + `/ctx` bind to layer stage | — |
| `command:` as non-root | `/tmp/npm-cache` (uid-scoped) + `/ctx` bind | `uid=<UID>,gid=<GID>` |
| `download:` | `/tmp/downloads` (shared across layers) | — |
| pixi builder stage | `/tmp/pixi-cache` + `/tmp/rattler-cache` | `uid=<UID>,gid=<GID>` |
| npm builder stage | `/tmp/npm-cache` | `uid=<UID>,gid=<GID>` |
| cargo inline | `/tmp/cargo-cache` | `uid=<UID>,gid=<GID>` |

UID/GID in non-root cache mounts are dynamic (from resolved image config). Flat `/tmp/<tool>-cache` paths avoid buildah permission issues with nested paths.

---

## data

Data candies stage files from the candy directory into volume bind-mount areas. Build-time: files COPY into `/data/<volume>/[dest/]`. Deploy-time: `charly config --bind <volume>` provisions them into bind directories; `charly update` merges non-destructively.

```yaml
my-app:
  candy:
    volume:
      - name: workspace
        path: "~/workspace"
    data:
      - src: data/notebooks
        volume: workspace
        dest: ""               # optional subdirectory within volume
```

**Data candies** are candies with only `data:` + `volume:` — no packages, no services, no plan steps. Valid standalone. **Data images** (`data_image: true` in charly.yml) are scratch-based — consumed via `charly config --data-from <image>`. See the `data:`/`volume:` example above.

---
