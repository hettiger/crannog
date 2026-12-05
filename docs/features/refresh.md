# refresh

- **Status:** Implemented
- **Use cases:** [Let a coding agent work autonomously](../use-cases/autonomous-agent.md)
- **Decisions:** [0015](../decisions/0015-git-causeway.md), [0027](../decisions/0027-cli-commands.md), [0031](../decisions/0031-process-starts.md)

## Summary

Updates a running crannog with the current state of the user's
repository while its sessions go on: for the agent, it is what
`git fetch origin` would be. [checkout](checkout.md) does the same when
no session runs.

## Usage

```sh
crannog refresh [branch]
crannog refresh -a
```

`branch` defaults to the checked-out branch; the crannog must exist, the
branch does not need to anymore. `-a` (`--all`) refreshes every running
crannog of the repository and takes no branch. `branch` completes to the
start branches of the repository's crannogs, running or not; after `-a`,
nothing completes.

## Behavior

Refreshing a crannog, here and in [checkout](checkout.md):

1. Pushes every local branch as `origin/*`, with force, and removes the
   `origin/*` of branches the repository no longer has:
   `git push --no-verify --no-signed --prune --no-follow-tags --recurse-submodules=no crannog::<slug> +refs/heads/*:refs/remotes/origin/*`.
2. Pushes every tag, with force:
   `git push --no-verify --no-signed --no-follow-tags --recurse-submodules=no crannog::<slug> +refs/tags/*:refs/tags/*`.
   A tag the user moved arrives moved, and the user's tag replaces the
   agent's tag of the same name. The crannog's tags of other names stay,
   also those the user deleted.

The crannog's local branches stay as they are, the start branch
included. Like the initial transfer, it goes to the crannog's URL, not
to a configured remote. Only committed history is pushed. The user's
`pre-push` hook does not run, and the pushes are never signed, whatever
`push.gpgSign` says: the crannog does not accept signed pushes.

`crannog refresh [branch]`:

- Fails if there is no crannog for the branch.
- Self-repair runs first, so a crannog without a session is stopped
  ([ADR 0019](../decisions/0019-sessions-and-auto-stop.md)).
- Takes the crannog's lock, waiting for other crannog commands, and
  refreshes it if it runs, also while sessions run. A stopped crannog is
  not started: crannog says that it is not running and that the next
  checkout refreshes it, and exits with 0.
- A failed push is an error.

`crannog refresh -a` refreshes the running crannogs one after the other,
by start branch, and skips the stopped ones and those destroyed while it
waited for them. If none runs, it says so and exits with 0. A failure is
reported for that crannog and the others are refreshed; then it fails.

The refresh has no timeout, like the initial transfer.
