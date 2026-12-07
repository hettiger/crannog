# global configuration

- **Status:** Implemented
- **Use cases:** [Let a coding agent work autonomously](../use-cases/autonomous-agent.md)
- **Decisions:** [0013](../decisions/0013-host-file-access.md), [0021](../decisions/0021-crannog-state-on-the-host.md), [0023](../decisions/0023-repository-configuration.md), [0036](../decisions/0036-network-subnets.md)

## Summary

`~/.crannog/config.yml`: settings of the user's Mac that apply to all
repositories. For now, the network pool.

## Usage

crannog creates the file when it first needs it and the file is missing,
with the defaults written out:

```yaml
# crannog's global configuration: settings of this Mac for all
# repositories. A key left out takes its default.
# https://github.com/hettiger/crannog/blob/main/docs/features/global-configuration.md

network:
  # Private IPv4 range the crannogs' networks get a /29 each from.
  pool: 10.231.0.0/16
```

Edit it as needed. crannog never changes an existing file. A key left out
takes its default, so does every key of an empty file. A deleted file is
created again the next time crannog needs it.

## Behavior

- **`network.pool`:** an IPv4 range in CIDR notation without host bits,
  within `10.0.0.0/8`, `172.16.0.0/12` or `192.168.0.0/16`, and at least
  a `/29` (a prefix length of 29 or less). Each crannog's internal
  network gets the first `/29` of it that overlaps no network of Apple
  Containers
  ([ADR 0036](../decisions/0036-network-subnets.md)). Change it if the
  default collides with a network of the Mac, e.g. one a VPN routes. A
  new pool applies to networks created afterwards; existing crannogs keep
  their subnets.
- **Created and read when needed:** when crannog creates a network, i.e.
  on building a crannog, e.g. on the first `crannog checkout`, and on
  recreating a missing network, in both cases before the image is built.
  Other commands neither create nor read it.
- **Creation:** atomic, so a command reading at the same time sees no
  partial file, and when two commands create it at once, one of them
  wins. Something else at its path, e.g. a symlink, is left alone.
- **Errors:** unknown keys, a value that is not a valid pool and a file
  that is not a regular file (e.g. a symlink,
  [ADR 0013](../decisions/0013-host-file-access.md)) are errors that name
  the file.
- **No approval:** the file is the user's own and does not come with a
  repository, unlike a [setup](setup.md)
  ([ADR 0024](../decisions/0024-setup-approval.md)).
