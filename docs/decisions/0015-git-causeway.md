# 0015. Git causeway via a remote helper over `container exec`

- **Status:** Accepted
- **Date:** 2026-10-31

## Context

The git causeway carries code into a crannog and the agent's results back
out. The repository must live inside the crannog
([ADR 0008](0008-apple-containers-runtime.md): no bind mounts for code), and
the agent must have no path to the user's repository on the host.

The user works with plain git (`fetch`, `push`, GUIs). crannog must not change
the user's SSH configuration (`~/.ssh`) by default, and connections to a
crannog must never offer the user's own SSH keys or ssh-agent. git cannot set
SSH options per remote: `core.sshCommand` applies to every remote of a
repository, including `origin`.

## Decision

- **Repository on a volume:** each crannog has a normal (non-bare)
  repository on its work volume
  ([ADR 0018](0018-volumes-and-repository-path.md)) that accepts pushes to
  its checked-out branch (`receive.denyCurrentBranch updateInstead`).
- **Remote helper:** crannog ships a git remote helper
  `git-remote-crannog`, which must be in `PATH`. It supports only the
  `connect` capability and pipes `git-upload-pack` and `git-receive-pack`
  through `container exec`. No SSH, port or keys are involved, and every git
  command that works with a remote works with it.
- **A remote per running crannog:** crannog adds the remote
  `crannog-<slug>` with the URL `crannog::<slug>`
  ([branch slug](0017-one-crannog-per-start-branch.md)) when it starts a
  crannog and removes it when it stops it. The remote fetches
  `+refs/heads/*`; its `HEAD` is not tracked (`followRemoteHEAD never`). If
  a remote of that name with another URL exists, it is the user's: crannog
  refuses to start and never removes it. The helper never starts a crannog;
  a stopped crannog has no remote. crannog never sets a branch's upstream.
- **Bringing work home:** besides plain git, `crannog merge` fetches the
  crannog's branches into its remote-tracking branches and fast-forwards
  the user's branch to the crannog's branch of the same name;
  `crannog push` then pushes it to its push remote or upstream
  ([ADR 0027](0027-cli-commands.md)). The fetch uses the crannog's URL,
  not the remote, with an explicit mapping and without tags.
- **Start branch:** a crannog starts from one of the user's branches, which
  is checked out in the crannog. The agent may create further branches and
  worktrees; there are no rules which branches a crannog may use.
- **Initial transfer:** crannog pushes all local branches and tags of the
  user's repository. Branches arrive as `origin/*` without a URL, so the
  crannog looks like a fresh clone; only the start branch is a local branch.
  Only committed history enters a crannog: uncommitted changes and untracked
  files (e.g. `.env`) stay on the host.
- **Refreshing:** `origin/*` belongs to the user's repository, so crannog
  keeps it current, as a `git fetch origin` would: it pushes every local
  branch to `origin/*` with force and removes the `origin/*` of branches
  the user deleted. It pushes every tag with force too: a tag the user
  made or moved is a decision of the user and wins over the agent's tag of
  the same name. Tags of other names are never removed, as they may be the
  agent's. The crannog's local branches, the start branch included, are
  never touched.
  `crannog checkout` refreshes a crannog that existed before when no
  session runs in it; a failure is only a warning, as the session matters
  more. While sessions run, the user refreshes with `crannog refresh`
  ([ADR 0027](0027-cli-commands.md)), so the state changes under a working
  agent only when the user asks for it.
- **No hooks on the host:** the initial transfer and the refresh skip the
  user's `pre-push` hook. Such hooks guard publishing, e.g. by running the
  tests or checking what leaves the machine; a crannog is a local sandbox,
  and nothing is published.
- **Destroy** happens only when the user asks for it, never automatically.
  crannog says that commits that are not in the user's repository and
  uncommitted changes in the crannog are lost, and the user confirms;
  `--yes` answers the confirmation. crannog does not look into the
  crannog to find out what that is: whoever destroys a crannog merges or
  fetches what they want to keep first. Nothing is started, fetched, recreated or
  built before a destroy, and crannog writes no refs in the user's
  repository.
- **Nothing to lose, nothing to ask:** work is in the work volume of a
  crannog that was built. The remains of an interrupted first build, in
  which no session ever ran, and a crannog without its work volume are
  destroyed without the confirmation, unless sessions run.
- **No changes to `~/.ssh`:** git and crannog's own shell access use
  `container exec`. SSH is only needed for tools on the host such as
  editors; the SSH causeway ([ADR 0032](0032-ssh-causeway.md)) is an
  opt-in the user adds to their SSH configuration.

A [spike](../spikes/git-causeway/README.md) confirmed the helper on Apple
Containers.

## Alternatives

- **git over SSH with an entry in `~/.ssh/config`** (e.g. an `Include` of a
  file managed by crannog): changes the user's SSH configuration, and a broken
  entry affects every SSH connection. Needs keys, ports and host key handling
  just for git.
- **Plain SSH remote URL:** uses the user's SSH config, keys and ssh-agent
  and asks to trust the host key on first connect.
- **`core.sshCommand` per repository:** also applies to `origin`.
- **One remote for all crannogs** (helper dispatching refs to crannogs): needs
  rules mapping branches to crannogs and considerably more helper code.
- **The user's branches as local branches in the crannog:** an agent
  could use `main` instead of `origin/main`, but every fetch from the
  crannog would bring all of them back, once per crannog, and refreshing
  them would overwrite or fail on the agent's commits to them.
- **Transferring only at the build:** the user's branches in a crannog
  go stale; the agent cannot merge what was merged on the host since.
- **Refreshing at every checkout, also next to running sessions:**
  technically harmless, but a second session would change `origin/*`
  under a working agent without the user asking for it; `crannog refresh`
  does that on purpose.
- **Pruning tags when refreshing:** crannog cannot tell a tag the user
  deleted from one the agent created; pruning would delete the agent's
  tags. A tag the user deletes stays in a crannog that has it.
- **Never overwriting tags when refreshing,** as `git fetch` does: a tag
  the user moves would keep its old target in the crannog, and the user's
  tag would lose to the agent's of the same name. Only adding the missing
  tags also means reading the crannog's tags first, and a tag the agent
  creates meanwhile makes the refresh fail.
- **Running the user's `pre-push` hook:** it would run at every checkout
  that refreshes, e.g. a whole test suite, and a hook that fails for a
  crannog, such as one that uploads Git LFS objects, would leave every
  crannog with a stale state.
- **The agent clones from the upstream host via the proxy:** misses the
  user's local, unpushed commits and bypasses the git causeway.
- **A remote named like the crannog or the branch:** not recognizable,
  clashes with remotes such as `origin`.
- **`crannog/<slug>` as remote name:** git supports slashes in remote names,
  but some tools assume the first path segment of a remote-tracking ref is
  the remote.
- **Fetching through the remote (`git fetch crannog-<slug>`) for
  `crannog merge`:** settings of the remote, which the user can change,
  could add destinations, and tags from the crannog would reach the
  user's repository, where a tag named like a branch changes what a
  short name means.
- **A remote from build to destroy:** the number of remotes grows with the
  crannogs lying around, and fetching a stopped crannog would need the
  helper to start it.
- **Showing what would be lost before a destroy** (branches with commits
  that are not in the user's repository, worktrees with uncommitted
  changes): crannog had to start a stopped crannog only to destroy it,
  fetch into temporary refs in the user's repository and delete them
  again, and handle a crannog it cannot check. That is a lot of code
  acting on the user's repository to tell users what a command named
  `destroy` does.
- **The same check without temporary refs** (`git ls-remote`, then a
  fetch without a destination): writes no refs, but still starts the
  crannog and still needs the case that it cannot check.

## Consequences

- `git remote` lists exactly the running crannogs. Remote-tracking refs of a
  crannog disappear when it stops and return after the next fetch once it
  runs again; work must be fetched and merged while a session runs.
- Removing a remote also removes upstream settings pointing to it.
- Work must be merged or branched in the user's repository to survive a
  destroy.
- `destroy` does not tell which branches or changes exist only in the
  crannog. Once a crannog is stopped, its remote-tracking refs are gone
  too, so only a session shows what is in it.
- A crannog that cannot start can still be destroyed.
- `git fetch origin` fails inside the crannog; agents need to be told,
  also that the user's branches are `origin/*` and that the user brings
  them up to date with `crannog refresh`.
- Git LFS objects and submodules are not transferred by the helper and need
  extra handling if required.
- Over `connect`, git uses protocol v0. This works, but ref negotiation is
  less efficient than v2 for repositories with many refs.
