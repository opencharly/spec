## Services: what a candy runs

`service:` is a map: the key is the service's name, the value is a `#Service`. An entry never names an init system
(D-CANDY-3). The `os` node decides which init runs it: one in a container, another in a virtual machine or on a host.
So one entry serves both, and a candy needs no second entry and no `-host` or `-pod` sibling for the same service.
An entry also switches its service on: it starts with the container or the machine.

```yaml
pricefeed:
  description: The price feed, as its own user.
  user:
    feed: {}
  service:
    pricefeed:
      exec: /usr/local/bin/pricefeed --listen 0.0.0.0:8080
      user: feed
      env: {PRICE_REGION: eu}
```

| Field | Meaning | Without it |
|---|---|---|
| `exec` | the command, in the foreground | the entry stands for the service that a package or a `file:` of the stack defines under this name |
| `user` | the account it runs as | not set |
| `restart` | `always`, `on_failure` or `never` | `always` |
| `after` | names of other services, by their keys, that run before it starts; never a unit or target of an init system | no order |
| `env` | environment variables, by name | none |
| `working_dir` | an absolute path | not set |
| `scope` | `system` or `user` | `system` |
| `stop_timeout` | how long a stop waits, such as `30s` | not set |
| `skill_dir`, `agent_dir` | for a harness: where its skills and agent definitions are installed | nothing is installed there |

A port is not a field of a service but an endpoint of the candy (`references/storage-and-network.md`, "Endpoints").

### A service a distribution ships

Install the package and name the service, without `exec`:

```yaml
broker:
  description: The message broker of the distribution.
  package: [mosquitto]
  service:
    mosquitto: {}
```

The service runs as the package sets it up, so only an init system the package brings a definition for can run it. Under
another one it is an error that names the service. To run it with a command of your own, give the entry an `exec`. Never
copy or edit the definition of the package.

An `exec` does not switch the package's own service off. A distribution that starts a service when its package is
installed, as Debian does, then runs both on a machine, and they meet on the same port. No field of a candy prevents
that. In a container only yours runs.

One entry means the same in a container and on a machine. The two can have different entries only where they have
different `os` nodes, by `os_override:` (below). With one `os` for both, give the entry an `exec`, which runs in both.

What only one init system knows, such as systemd's wait until the network is online, goes into a definition you write
yourself (D-CANDY-3): place it with `file:`, and name the service without an `exec`. Only that init system can then run
it.

### What differs between systems

Put it under `os_override:`, by the name of an `os` node or of its family. It adds to what the candy has for all systems, so a
package that has another name on each stands only there (`references/fields-and-package.md`, "Package content in the
signed schema"). A service named in both places is the one under `os_override:`.

```yaml
redis:
  description: A Redis-compatible server on port 6379.
  service:
    redis: {exec: /usr/bin/redis-server --port 6379, user: redis}
  os_override:
    debian:
      package: [redis]
    arch:
      package: [valkey]
      service:
        redis: {exec: /usr/bin/valkey-server --port 6379, user: valkey}
```

### When one command is not enough

An `env` value may name `${NAME}`, for a `var` of the candy or a name charly supplies such as `${HOME}`, and nothing
more (D-SCH-7): no fallback such as `${A:-default}`. For a fallback, a `mkdir` on a mounted volume or any other
preparation, bring a start script of your own and let it end with `exec`:

```yaml
my-daemon:
  description: A daemon that prepares its data directory first.
  file:
    /opt/my-daemon/start.sh:
      mode: "0755"
      content: |
        #!/bin/bash
        set -e
        mkdir -p /data/my-daemon
        exec my-daemon --region "${REGION:-eu}"
  service:
    my-daemon: {exec: /opt/my-daemon/start.sh}
```

Write the script yourself, in the candy, instead of running an upstream project's own start or install script: those
often expect to be root and change the system while they run.

### Check it

`charly box validate` refuses a field that is not in the table. To prove that the service runs, add a check with
`phase: ready` or `phase: deployment` to the candy's `step:` (`/charly-check:check`).
