## Security Declaration

```yaml
my-app:
  candy:
    security:
      privileged: false
      cap_add:
        - SYS_PTRACE
      devices:
        - /dev/dri
      security_opt:
        - label:disable
      group_add:
        - keep-groups
      mount:
        - /dev/input:/dev/input:rw
        - tmpfs:/run/udev:rw,size=1m
      shm_size: "1g"
      memory_max: "8g"         # hard limit
      memory_high: "6g"        # soft limit
      memory_swap_max: "0"     # disable swap
      cpus: "4.0"              # CPU quota
```

Security settings merge across candies (union for lists; `privileged` true if any candy sets it; smallest-wins for resource caps). Box-level `security:` in `charly.yml` overrides `privileged` and replaces resource caps.

Resource caps (memory / cpus) bound the blast radius of a Chrome crash loop on the chrome candy. See `/charly-selkies:chrome` (Resource Caps) and `/charly-infrastructure:supervisord` for the (generic) eventlistener pattern.

---

## secrets (image-owned)

```yaml
my-app:
  candy:
    secret:
      - name: api-key                # Podman secret `charly-<image>-<name>`
        target: /run/secrets/api_key # mount path (default: /run/secrets/<name>)
        env: API_KEY                 # fallback env var if Podman secrets unavailable
```

Metadata only lives in OCI labels. Values are auto-generated per instance at `charly config` time. Use for image-internal secrets (like `db-password`). For user-owned credentials (API keys, auth tokens), use `secret_accept` / `secret_require` instead.

---

## env_provide / env_require / env_accept

Cross-container environment-variable service discovery. `env_provide` is the supply side; `env_require` (mandatory) and `env_accept` (opt-in) are the demand side.

```yaml
my-app:
  candy:
    env_provide:
      OLLAMA_HOST: "http://{{.ContainerName}}:11434"
      PGHOST: "{{.ContainerName}}"
      PGPORT: "5432"
    env_require:
      - name: DATABASE_URL
        description: "Postgres connection URL"
        default: "postgres://localhost:5432/app"
    env_accept:
      - name: HTTP_PROXY
        description: "Upstream HTTP proxy (optional)"
```

`{{.ContainerName}}` resolves at `charly config` time. `env_provide` values are injected only into consumers that declare matching `env_accept` or `env_require` (opt-in filtering — prevents env var leakage). Missing `env_require` without a default is a hard error at `charly config`; missing `env_accept` silently drops the var.

See `/charly-core:charly-config` (`--update-all` flag, provides filtering) and `/charly-core:deploy` (charly.yml `provides:` section) for the full lifecycle.

## secret_accept / secret_require

Credential-backed env vars. Same YAML shape as `env_accept` / `env_require`, but values flow through the credential store (keyring → config) and arrive via Podman secrets — **never plaintext in charly.yml or the quadlet**.

```yaml
my-app:
  candy:
    secret_require:
      - name: WEBUI_ADMIN_PASSWORD
        description: "Initial admin account password"
    secret_accept:
      - name: OPENROUTER_API_KEY
        description: "API key for OpenRouter LLM inference"
        key: charly/api-key/openrouter   # optional override; default charly/secret/<NAME>
```

Use for API keys, passwords, auth tokens. `key:` override must match `^charly/<service>/<key>$` (lowercase). Multiple candies sharing the same upstream credential (e.g. `charly/api-key/openrouter`) all resolve to the same stored value. See `/charly-build:secrets` for the credential-store chain, rotation, and `-e NAME=VAL` auto-import.

## mcp_provide / mcp_require / mcp_accept

Cross-container MCP server discovery. Consumers receive `CHARLY_MCP_SERVERS` as a JSON env var at `charly config` time.

```yaml
my-app:
  candy:
    mcp_provide:
      - name: jupyter
        url: "http://{{.ContainerName}}:8888/mcp"
        transport: http              # or "sse"
    mcp_accept:
      - name: jupyter
        description: "JupyterLab CRDT MCP server for notebook manipulation"
```

**Pod-aware:** when provider and consumer share a container, URLs resolve to `localhost` (local wins over remote for same-named entries). **Naming is the service contract** — keep `name:` stable across candy/package/box renames.

**Testing the endpoint:** once a candy is deployed, `charly check live <image> --filter mcp` runs the candy's declarative `mcp:` check steps (served out-of-process by candy/plugin-mcp) — `ping` verifies the server is alive, `list-tools` enumerates the tool catalog. Both are authorable as `mcp:` `check:` steps scoped `context: [deploy]` in the candy's `plan:`. The full verb reference (methods, URL rewriting, port-publishing gotcha, validator rules) lives in `/charly-build:charly-mcp-cmd`.

---
