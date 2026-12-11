# setup

- **Status:** Implemented
- **Use cases:** [Let a coding agent work autonomously](../use-cases/autonomous-agent.md)
- **Decisions:** [0009](../decisions/0009-iron-proxy-proxy-causeway.md), [0033](../decisions/0033-proxy-secrets.md), [0018](../decisions/0018-volumes-and-repository-path.md), [0020](../decisions/0020-readiness-marker.md), [0023](../decisions/0023-repository-configuration.md), [0024](../decisions/0024-setup-approval.md), [0025](../decisions/0025-configuration-schema.md), [0029](../decisions/0029-managed-instructions-block.md), [0035](../decisions/0035-shared-directory.md)

## Summary

The format of a repository's `.crannog/`: `config.yml`, `iron-proxy.yaml`
and `container/`, and what crannog expects of them.

## Usage

```
.crannog/
  config.yml
  iron-proxy.yaml
  container/
    Dockerfile
```

All three are required. `crannog preset publish` writes a preset as a
starting point.

Symlinks in `.crannog/` are an error. Text files, which `git diff` shows in
the approval diff, must not contain control characters other than tab and
line breaks (LF or CRLF): escape sequences, or a carriage return without a
line feed, could hide lines in the terminal. A file with
a NUL byte in its first 8000 bytes is binary, as for `git diff`, and may
contain anything.

## Behavior

### `config.yml`

```yaml
session:
  command: claude --dangerously-skip-permissions
resources:
  cpus: 4
  memory: 4G
proxy:
  image: docker.io/ironsh/iron-proxy:0.61.0@sha256:...
env:
  HTTPS_PROXY: ${CRANNOG_PROXY_URL}
secret_env:
  claude-subscription-token:
    CLAUDE_CODE_OAUTH_TOKEN: sk-ant-oat01-proxy-claude-subscription-token
mounts:
  - source: ${CRANNOG_CA_DIR}
    target: /etc/crannog
    readonly: true
```

- Scalars are read as written (`cpus: 4` is `"4"`) and passed to
  `container` as `--cpus` and `--memory`.
- A mount's `source` is absolute or starts with `~/`, and must exist. Its
  `target` is absolute and not `/work`, `/state` or below them.
- `secret_env` maps a [secret](secret.md)'s name to variables that are
  set in the crannog only if the secret applies to it, on any level:
  placeholders the proxy swaps for the secret
  ([`iron-proxy.yaml`](#iron-proxyyaml)). Secrets without variables need
  no entry. A name that cannot name a secret is an error, and so is a
  variable set under `env` and `secret_env`, or under two secrets.
  Without crannog's keychain, no secret applies; a `config.yml` without
  `secret_env` never reads it.
- `crannog checkout -- command...` replaces `session.command`.

### Variables

| Variable | Value | Meaning |
| -------- | ----- | ------- |
| `CRANNOG_AGENTS_DIR` | `~/.crannog/agents` | Host path, for mounts |
| `CRANNOG_CACHE_DIR` | `~/.crannog/cache` | Host path, for mounts |
| `CRANNOG_CA_DIR` | `~/.crannog/repositories/<id>/crannogs/<slug>/ca` | Host path, for mounts |
| `CRANNOG_SHARED_DIR` | `~/.crannog/repositories/<id>/shared` | Host path, for mounts |
| `CRANNOG_REPO_DIR` | `/work/<host path>` | Path in the crannog |
| `CRANNOG_PROXY_URL` | `http://crannog-proxy:8080` | URL in the crannog |

Interpolation supports exactly `$VAR`, `${VAR}`, `${VAR:-default}` and `$$`;
any other `$` is an error, and a default cannot contain `$`. An unknown
`CRANNOG_*` variable and an unset variable without a default are errors.

Values under `secret_env` are interpolated too, also for secrets that do
not apply; errors name them as `secret_env.<secret>.<VAR>`.

Variables from the host, and which secrets apply to the crannog, are read
when the crannog is built or rebuilt, by every `crannog apply` and by a
checkout without running sessions. An unset variable, or crannog's
keychain failing to open, is reported before any approval or
confirmation. If the values differ from those the crannog's containers
were created with, the crannog is rebuilt with them, like
`docker compose up` recreates a container; crannog compares a checksum of
the interpolated `config.yml`, with the variables of the secrets that
apply, kept in the crannog's `config-checksum` file. A checkout next to
running sessions reads neither and joins the crannog as it runs.

The managed instructions block
([ADR 0029](../decisions/0029-managed-instructions-block.md)) is written
where `CRANNOG_AGENTS_DIR` itself, not a directory below it, is mounted
writable; without such a mount, none is written. crannog records that path
in the crannog's `agents-dir-mount` file when it creates the containers.

### Shared directory

`CRANNOG_SHARED_DIR` is the repository's
[shared directory](../glossary.md#shared-directory), for its crannogs to
share files. The default preset mounts it writable at `/shared`. The
managed instructions block tells agents that `/shared`, if it exists,
belongs to them.

- crannog creates it when it builds or rebuilds a crannog, and never reads
  or writes in it. Destroy leaves it in place.
- It belongs to the repository's id: after the repository is moved, its
  crannogs get a new, empty one, and the old one stays under the old id.
- On the host, the files there are written by agents. Read them from
  inside a crannog, or on the host without running anything there: no git
  (a shell prompt with the git status runs it too), no editor project, no
  saving or copying that follows symlinks, no agent that follows their
  instructions ([ADR 0035](../decisions/0035-shared-directory.md)).

### `iron-proxy.yaml`

The proxy runs with `-config /etc/iron-proxy/iron-proxy.yaml`; crannog
mounts the crannog's `proxy/` directory read-only at `/etc/iron-proxy`. It
holds crannog's copy of `iron-proxy.yaml` and the CA (`ca.crt`, `ca.key`).
The proxy has a tmpfs at `/run/secrets` with the crannog's
[secrets](secret.md). crannog relies on:

- the proxy listening on `:8080` (`CRANNOG_PROXY_URL`),
- the CA at `/etc/iron-proxy/ca.crt` and `ca.key`,
- the health endpoint `http://127.0.0.1:9090/healthz`, which crannog waits
  for,
- the management API at `http://127.0.0.1:9092`, reloaded with the key in
  `IRON_MANAGEMENT_API_KEY`.

A secret is read as a file, `/run/secrets/<name>`, which
`crannog secret set` provides. Every rule that adds a secret to requests
sets `require_tls: true`: a request over plain HTTP then keeps its
placeholder. crannog does not check this; the default preset's
`iron-proxy.yaml` does it for Claude Code's subscription token and an
OpenAI API key. A
placeholder goes under `secret_env` in `config.yml`, so that the crannog
has it only while the proxy has a secret to swap it for.

### Setup hash

sha256 in hex over the files sorted by path; per file
`path NUL x|- NUL length NUL content`, where `x` marks the executable bit.
Files of the bundled presets are never executable.

### Custom images

- The crannog's image provides `sh`, and `getent` or a passwd entry for
  `agent`; a session runs in `agent`'s login shell, else `/bin/sh`.
  [paste](paste.md) needs `tar` too.
- Its entrypoint writes the [readiness marker](../glossary.md#readiness-marker)
  once the crannog is prepared, then idles. Without a TERM trap,
  `container stop` waits for its timeout.
- The proxy image provides `sh` and `wget` for the health check and the
  reload, reads a PEM certificate and a PKCS #8 key, and does not write its
  configuration directory.
