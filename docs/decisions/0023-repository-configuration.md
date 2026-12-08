# 0023. Repository configuration in `.crannog/`

- **Status:** Accepted
- **Date:** 2026-11-01

## Context

A crannog needs an image, environment variables, mounts and a proxy
configuration. Some of these crannog needs itself (proxy, CA, agent homes,
caches), others depend on the repository. The configuration should be
transparent and flexible from the start, without compose.

With several git worktrees, the working tree of the start branch may not be
the one the user is looking at.

## Decision

- **Per repository, in the repository:** each
  [repository](../glossary.md#repository) has a `.crannog/` directory, its
  [setup](../glossary.md#setup). Settings of the user's Mac that apply to
  all repositories, such as the network pool
  ([ADR 0036](0036-network-subnets.md)), are the
  [global configuration](../glossary.md#global-configuration). It is
  not versioned and needs no approval: it is the user's own and does not
  come with a repository.
- **The global configuration is set with commands:** `crannog config`
  lists, gets, sets and unsets its keys
  ([ADR 0027](0027-cli-commands.md), [config](../features/config.md)).
  `set` checks a value before it takes it. crannog keeps the keys set in
  `~/.crannog/config.yml`, a file of its own that crannog never tells the
  user to edit and never creates on its own; without it, or without a
  key in it, the defaults apply. Keys crannog does not know, e.g. of a
  newer version, are ignored and kept.

  ```
  .crannog/
    config.yml        # session, resources, proxy image, env, mounts
    iron-proxy.yaml   # native iron-proxy configuration
    container/        # build context
      Dockerfile
      ...             # files the Dockerfile copies
  ```

- **`config.yml`** also lists what crannog itself needs (proxy variables,
  CA, agent homes, caches), so nothing is hidden. Its schema is
  [ADR 0025](0025-configuration-schema.md).
- **`iron-proxy.yaml`** is iron-proxy's own format, without an abstraction
  on top. crannog relies on a few conventions in it
  ([setup](../features/setup.md)). Secret values never appear in the file.
- **Build context:** `container/` only. Other files in `.crannog/` never
  reach the image.
- **Source:** crannog reads `.crannog/` from the working tree, uncommitted
  changes included, only if the start branch is checked out in the current
  worktree. Otherwise it reads the start branch's latest commit. Without
  `.crannog/` there, it uses the preset `default`
  ([ADR 0026](0026-presets.md)). crannog always prints the source (e.g.
  `from feature/x (commit a1b2c3d)`, `from working tree (uncommitted
  changes)`, `from preset default`) and says so if uncommitted changes to
  `.crannog/` in the current worktree are not used.
- **Only an approved setup is used**
  ([ADR 0024](0024-setup-approval.md)): the image is built from it, the
  configuration is read from it, and the proxy receives a copy of its
  `iron-proxy.yaml`.

## Alternatives

- **Compose file:** not available with Apple Containers
  ([ADR 0008](0008-apple-containers-runtime.md)).
- **Everything in the repository, without a global configuration:**
  settings of the Mac would travel with the repository to other Macs and
  differ between repositories on one Mac.
- **A global configuration the user edits:** a mistake only shows when
  crannog next reads the file, e.g. when building a crannog, and the user
  has to learn its format and where it is. Commands check the value at
  once, complete the keys and leave crannog free to change the file.
- **Rejecting keys crannog does not know:** after using a newer version,
  an older one would fail on the newer one's keys.
- **Settings of the Mac in environment variables:** invisible, and must
  be set where every crannog command, including one started from an app,
  sees them.
- **TOML:** the user prefers YAML.
- **Wrapping iron-proxy's configuration in `config.yml`:** loses features and
  costs work on every iron-proxy update.
- **`.crannog/` as build context:** everything in `.crannog/` would reach the
  builder.
- **Mounting the project's `iron-proxy.yaml` into the proxy:** a merged change
  would take effect on the next reload without approval.
- **Reading the working tree of any worktree:** uses uncommitted changes the
  user does not see from where they are.

## Consequences

- The setup of a crannog is visible and versioned with the repository and can
  differ per branch.
- Users can break crannog by changing the values it relies on; nothing is
  enforced.
- Users who change `.crannog/` in one worktree and apply it to a branch
  checked out elsewhere must commit first.
