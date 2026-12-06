## Volume Declaration

```yaml
my-app:
  candy:
    volume:
      - name: data
        path: "~/.myapp"
      - name: cache
        path: "~/.cache/myapp"
        sharing: shared
```

Names must match `^[a-z0-9]+(-[a-z0-9]+)*$`. Docker/podman volume names become `charly-<image>-<name>`. Collected across the full image base chain; first declaration wins.

`sharing:` chooses the store's scope (D-VOL-1, D-VOL-2, D-CANDY-8): `exclusive` (the DEFAULT) is one stored directory per realized deployment instance; `shared` is one stored directory per BOX, mounted by every deployment of that box. Sharing is orthogonal to backing — an encrypted store can be shared, as one box-scoped store. The image label carries the resolved volume list including `sharing`, so a pulled artifact keeps the contract; a deployment receives the resolved list and cannot add a volume the box does not declare.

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
