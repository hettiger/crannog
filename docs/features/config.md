# config

- **Status:** Implemented
- **Use cases:** [Let a coding agent work autonomously](../use-cases/autonomous-agent.md)
- **Decisions:** [0013](../decisions/0013-host-file-access.md), [0021](../decisions/0021-crannog-state-on-the-host.md), [0023](../decisions/0023-repository-configuration.md), [0027](../decisions/0027-cli-commands.md), [0036](../decisions/0036-network-subnets.md)

## Summary

Lists, gets, sets and unsets the
[global configuration](../glossary.md#global-configuration): settings of
the user's Mac that apply to all repositories. For now, the network pool.

## Usage

```sh
crannog config list
crannog config get <key>
crannog config set <key> <value>
crannog config unset <key>
```

All of them work outside a repository. `get`, `set` and `unset`
complete the keys; `unset` only those that are set.

## Keys

- **`network.pool`** (default `10.231.0.0/16`): the
  [network pool](../glossary.md#network-pool), an IPv4 range in CIDR
  notation without host bits, within `10.0.0.0/8`, `172.16.0.0/12` or
  `192.168.0.0/16`, and at least a `/29` (a prefix length of 29 or less).
  Each crannog's internal network gets the first `/29` of it that overlaps
  no network of Apple Containers
  ([ADR 0036](../decisions/0036-network-subnets.md)). Change it if the
  default collides with a network of the Mac, e.g. one a VPN routes. A
  new pool applies to networks created afterwards; existing crannogs keep
  their subnets.

## Behavior

### list

All keys with their values in effect; a key that is not set has its
default, marked:

```
KEY           VALUE
network.pool  10.231.0.0/16 (default)
```

### get

Prints the value in effect and nothing else, the default if the key is
not set, e.g. for scripts: `crannog config get network.pool`.

### set

Checks the key and the value, then sets it and says when it applies:

```
✓ network.pool is set to 192.168.200.0/24
It applies to networks created from now on; existing crannogs keep their subnets
```

A value equal to the default is set too: it stays when a later version of
crannog changes the default.

### unset

Removes the key, so that it has its default:
`✓ network.pool is unset; the default 10.231.0.0/16 applies`. A key
that is not set is no error; it says that the default applies.

### The file

- **`~/.crannog/config.yml`** holds the keys that are set. It is
  crannog's: the commands above are the way to change it. A missing file
  or key means the default; crannog never creates the file on its own,
  only `set` does, and `unset` leaves an empty file behind.
- **Written atomically:** `set` and `unset` replace the whole file, so a
  command reading at the same time sees no partial file. Of two run at
  once, the later one wins.
- **Keys crannog does not know**, e.g. those of a newer version, are
  ignored and kept when `set` or `unset` write the file.
- **Read when needed:** by the `config` commands and when crannog creates
  a network: on building a crannog, e.g. on the first `crannog checkout`,
  before it asks for approval, and on recreating a missing network
  before the image is built. Other commands do not read it.
- **Errors:** an invalid value, in `config list`, `config get` or when
  creating a network, is an error that says to change it with
  `crannog config set` or to return to the default with
  `crannog config unset`; both work despite it. A file crannog cannot
  read, or something other than a regular file at its path (e.g. a
  symlink, [ADR 0013](../decisions/0013-host-file-access.md)), is an
  error that names the file and says that deleting it returns all
  settings to their defaults; `set` and `unset` leave it alone.
- **No approval:** the settings are the user's own and do not come with a
  repository, unlike a [setup](setup.md)
  ([ADR 0024](../decisions/0024-setup-approval.md)).
