# 0036. Subnets of crannogs' networks

- **Status:** Accepted
- **Date:** 2026-12-06

## Context

Every crannog has its own internal network
([ADR 0008](0008-apple-containers-runtime.md)), created with
`container network create --internal`. Without `--subnet`, vmnet picks
the subnet of such a network from `192.168.128.0/24` to
`192.168.137.0/24`: 10 subnets for all internal networks on the Mac,
leftovers included. NAT networks such as `default` come from another,
larger range.

With all 10 taken, `container network create --internal` never returns:
the network's helper never answers, apparently because vmnet does not
return from creating the network. The API server of
Apple Containers holds its lock over all networks while it waits for the
helper, without a timeout, so every later `network create` and
`network delete` hangs too, also after the CLI is killed, until
`container system stop` and `container system start`. crannog commands
that create or delete a network hung with it.

Reproduced without crannog on `container` 1.7.1 and macOS 27.2.1. With
an explicit `--subnet`, internal networks keep working with the 10 taken:
the proxy reaches the internet, the crannog reaches the proxy and not the
internet, the Mac reaches the crannog, the subnet survives a restart of
Apple Containers, and 39 more networks with a `/29` each were created
without a hang.

## Decision

- **crannog picks the subnet** of every network it creates and passes it
  with `--subnet`.
- **A `/29` per crannog:** room for the gateway, the proxy and the
  crannog.
- **From the network pool:** the range `network.pool` of the
  [global configuration](../glossary.md#global-configuration), by
  default `10.231.0.0/16`. It must be a private IPv4 range (vmnet accepts
  no other) of at least a `/29` (a prefix length of 29 or less).
- **The first free subnet:** the first `/29` of the pool that overlaps
  no network in `container network list`, whatever created it. The API
  server refuses an overlapping subnet; if another network took the
  subnet in the meantime, e.g. one of a crannog built at the same time,
  crannog tries the next free one, in up to 5 attempts in all. A full
  pool is an error that names the pool and how to change it.
- **Existing networks stay:** a network created with a subnet from vmnet
  keeps it until crannog creates the network again. A changed pool only
  applies to networks created afterwards.
- **Network commands are bounded** by the 60 seconds of every other
  command crannog runs against the runtime
  ([ADR 0020](0020-readiness-marker.md)). A timeout says that Apple
  Containers must be restarted, since it hangs on network commands until
  then.

## Alternatives

- **One internal network for all crannogs:** no limit, but every crannog
  would reach every other one and its proxy: services in another crannog,
  e.g. a database without a password, and through another proxy that
  proxy's allowlist and secrets.
- **NAT networks:** not limited to 10, but give the crannog a way to the
  internet that bypasses the proxy.
- **Subnets from vmnet, only with timeouts:** turns the hang into an
  error, but still allows only 10 crannogs on a Mac.
- **A `/24` per crannog:** wastes addresses; a pool of the same size holds
  32 times fewer crannogs.
- **A pool that cannot be configured:** any fixed range collides with
  the networks of some Macs, e.g. a company VPN that routes `10.0.0.0/8`.
- **The pool in the repository's setup:** a setting of the Mac; it would
  travel with the repository to other Macs and differ between
  repositories on one Mac.

## Consequences

- The network no longer limits the number of crannogs: the default pool
  holds 8192 networks. Memory limits the crannogs that run at a time.
- crannog only sees the networks of Apple Containers. A pool that
  overlaps a network of the Mac, e.g. one a VPN routes, is not detected;
  the user changes `network.pool` with `crannog config set`.
- A runtime that hangs for another reason still needs a restart, but
  crannog says so after 60 seconds instead of hanging.
