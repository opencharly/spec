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
| `exec` | the command, in the foreground | the entry stands for the service that a package of the candy installs under this name |
| `user` | the account it runs as | not set |
| `restart` | `always`, `on_failure` or `never` | `always` |
| `after` | names of other services, by their keys, that run before it starts; never a unit or target of an init system | no order |
| `env` | environment variables, by name | none |
| `working_dir` | an absolute path | not set |
| `scope` | `system` or `user` | `system` |
| `stop_timeout` | how long a stop waits, such as `30s` | not set |
| `skill_dir`, `agent_dir` | for a harness: where its skills and agent definitions are installed | nothing is installed there |

A port is not a field of a service. Declare it beside `service:`, as
`provide: {endpoint: {pricefeed: {port: 8080}}}`.

### A service a distribution ships

Install the package and name the service, without `exec`:

```yaml
broker:
  description: The message broker of the distribution.
  package: [mosquitto]
  service:
    mosquitto: {}
```

The service runs as the package sets it up, and only an init system the package brings a definition for can run it. Where
the candy also goes into a container, give the entry an `exec`: the command then runs the same way in both places. There is
no form for "the package's definition here, a command there".

What only one init system knows, such as systemd's wait for the network, is a file like any other. Add it beside the
definition of the package, and never copy or edit that definition:

```yaml
broker-online:
  description: The message broker of the distribution, started once the network is online.
  package: [mosquitto]
  file:
    /etc/systemd/system/mosquitto.service.d/online.conf:
      content: |
        [Unit]
        Wants=network-online.target
        After=network-online.target
  service:
    mosquitto: {}
```

A changed start command for such a machine goes into the same file: `[Service]`, an empty `ExecStart=`, then the new one.

### What differs between systems

Put it under `os_override:`, by the name of an `os` node or of its family. The most specific key wins.

```yaml
redis:
  description: A Redis-compatible server on port 6379.
  package: [redis]
  service:
    redis: {exec: /usr/bin/redis-server --port 6379, user: redis}
  os_override:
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
