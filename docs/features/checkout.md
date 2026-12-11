# checkout

- **Status:** Implemented
- **Use cases:** [Let a coding agent work autonomously](../use-cases/autonomous-agent.md)
- **Decisions:** [0010](../decisions/0010-proxy-address.md), [0013](../decisions/0013-host-file-access.md), [0014](../decisions/0014-host-stays-out-of-guest-writable-directories.md), [0015](../decisions/0015-git-causeway.md), [0016](../decisions/0016-git-author-from-the-host.md), [0019](../decisions/0019-sessions-and-auto-stop.md), [0020](../decisions/0020-readiness-marker.md), [0021](../decisions/0021-crannog-state-on-the-host.md), [0022](../decisions/0022-rebuilds.md), [0023](../decisions/0023-repository-configuration.md), [0024](../decisions/0024-setup-approval.md), [0025](../decisions/0025-configuration-schema.md), [0026](../decisions/0026-presets.md), [0027](../decisions/0027-cli-commands.md), [0029](../decisions/0029-managed-instructions-block.md), [0032](../decisions/0032-ssh-causeway.md), [0033](../decisions/0033-proxy-secrets.md), [0035](../decisions/0035-shared-directory.md), [0036](../decisions/0036-network-subnets.md)

## Summary

Opens a session in the crannog of a start branch, building, rebuilding
or starting the crannog as needed, and refreshing it when no session
runs. With `-d` the session is detached: crannog
returns and the crannog keeps running in the background.

## Usage

```sh
crannog checkout [branch] [-- command...] [--yes]
crannog checkout -d [branch] [-- command...] [--yes]
```

`branch` defaults to the checked-out branch and must be a local branch.
The command after `--` replaces `session.command`; each argument is passed
unchanged (`crannog checkout -- claude -p "say hi"`). `--yes` answers
confirmations, never setup approvals. `-d` (`--detach`) starts a
[detached session](#detached-sessions). `branch` completes to the local
branches.

## Behavior

1. Repairs the repository's crannogs (stops those without a session,
   removes stale `crannog-*` remotes).
2. Reads `.crannog/`: from the working tree if the branch is checked out in
   the current worktree, otherwise from the branch's latest commit, else the
   preset `default`. Prints the source and a note if uncommitted changes in
   this worktree are not used. An invalid `config.yml` is an error, as is a
   text file with control characters other than tab and line breaks
   (LF or CRLF, [setup](setup.md)), so escape sequences cannot hide lines of the
   approval diff. A `.crannog` file or symlink is an error, as is a symlink
   anywhere in `.crannog/`; a directory deleted in the working tree counts
   as missing, even if its files are still in the index.
3. Records the repository's git common dir in `repositories/<id>/path`
   and takes the crannog's lock, waiting for other crannog commands.
4. New crannog: removes the remains of an interrupted build first (a
   recorded branch without a hash): the containers, network and volumes
   that exist, whichever part of them the build got to. Without a recorded branch, containers,
   a network or volumes that already exist with the crannog's names are an
   error that lists them for the user to remove; crannog changes none of
   them ([ADR 0021](../decisions/0021-crannog-state-on-the-host.md)).
   Reports unset host variables of `config.yml`, then
   asks for approval of content not
   approved before (diff to the most recent approval; presets need none),
   builds the image if missing, pulls the proxy image, generates the CA
   (ECDSA P-256, valid for 20 years), creates the network with the first
   free `/29` of the network pool of the
   [global configuration](config.md)
   ([ADR 0036](../decisions/0036-network-subnets.md)), volumes, proxy and
   crannog, starts them, adds the remote `crannog-<slug>`, initializes the
   repository at `/work/<host path>` and pushes all branches as `origin/*`,
   all tags and the start branch directly to the crannog URL, ignoring a
   remote's separate `pushurl`, never submodules, whatever
   `push.recurseSubmodules` says, never signed, whatever `push.gpgSign`
   says, and without the `pre-push` hook. On
   failure, everything created is removed again; if that fails in part,
   the host state stays and the next checkout tries again. A declined approval or a failed build leaves no host
   directory behind, so `crannog destroy` reports that there is no
   crannog.
5. Existing crannog: if a container, the network or the state volume is
   missing, lists what is missing and recreates it from the crannog's
   setup with a rebuild; the work volume stays as it is, a new state
   volume is empty. A missing work volume is an error that points to
   `crannog destroy`
   ([ADR 0021](../decisions/0021-crannog-state-on-the-host.md)).
   Without running sessions, reads the host variables of `config.yml`
   and, with `secret_env`, which secrets apply: an unset variable is an
   error, and other values than the containers were created with mean a
   rebuild, which crannog announces
   ([setup](setup.md#variables)). Next to running sessions it reads them
   only for a rebuild.
   If `.crannog/` differs from the crannog's copy, asks
   for approval (new content) or confirmation (a rebuild that ends running
   sessions), then reloads the proxy (only `iron-proxy.yaml` changed) or
   rebuilds both containers. A rebuild first ends the running sessions
   like [destroy](destroy.md). With running sessions and no other question,
   asks before starting another session; without a terminal it only warns.
   Starts proxy and crannog if stopped: a proxy that starts gets its
   [secrets](secret.md) before the crannog starts. Waits for the readiness
   marker and adds the remote. A foreign remote of that name is an error.
   If no session runs then, also after a rebuild that ended them,
   [refreshes](refresh.md) the crannog: the local branches as `origin/*`,
   the tags. With running sessions it leaves that to `crannog refresh`.
   A failed refresh is a warning; the session starts with the crannog's
   previous state.
6. Before the session: writes `crannog-proxy` to `/etc/hosts`, mirrors
   `user.name` and `user.email` of the host repository and updates the
   managed instructions block in each agent home, from inside the crannog.
   Prepares the [SSH causeway](ssh.md): its keys and Host block on the
   host, its keys in the crannog. If that fails, it warns and goes on.
7. Registers the session (`sessions/<uuid>.yml`, locked), releases the lock and
   runs the command as `agent` in the agent's login shell in the
   repository, with a terminal if stdin and stdout are terminals and
   crannog runs in their foreground. crannog ignores Ctrl-C (the terminal
   passes it to the session) and passes SIGTERM and SIGHUP on. A session
   killed by a signal gives exit code 128 + signal.
8. When the session ends: if no other session runs, stops crannog and proxy
   and removes the remote. If the crannog was destroyed while the session
   ran, says so and leaves no host directory behind. Exits with the
   session's exit code.

The crannog remote is temporary. Removing it also removes Git's upstream
configuration for local branches tracking that remote; their local branches
and commits remain. Starting another session recreates the remote, not those
upstream settings.

crannog generates the CA on the host. The host never touches the agent
homes, the caches and the repository's
[shared directory](setup.md#shared-directory), which crannogs can write to;
it only creates their directories when it builds or rebuilds a crannog. The
crannog creates the agent homes and writes the block itself, if the agent
homes are mounted writable (`CRANNOG_AGENTS_DIR`). The proxy mounts its directory read-only. A
symlinked directory in crannog's state in `~/.crannog` is an error, never
followed. The approval diff is `git diff --no-index` between directories
named `approved` and `.crannog`, built in a temporary directory
`crannog-diff-*` in `$TMPDIR` and shown with git's pager in a terminal.
crannog's own messages go to stderr.

A lock removed or replaced while checkout waits to start a session is an
error with a retry hint. Remote cleanup refuses changed fetch mappings rather than deleting
unrelated refs.

The session file is named with a UUID of version 7 and holds, as YAML,
the command the session runs in the login shell (`command`), whether the
session is detached (`detached`) and when it was registered
(`started_at`). It is deleted when the session has ended, that of a
detached session by the next crannog command in the repository.

The 60-second deadline for the proxy health and the readiness marker
([ADR 0020](../decisions/0020-readiness-marker.md)) also ends a probe that
hangs, and bounds every command crannog runs in the crannog before the
session (`/etc/hosts`, git author, instruction files, SSH keys), `container list`
and the network commands; a network command that times out says to restart
Apple Containers with `container system stop` and `container system start`
([ADR 0036](../decisions/0036-network-subnets.md)).
Building the image, pulling the proxy image, the repository transfer, the
refresh and the session itself have no timeout. The output of build and pull is shown
as it happens.

## Detached sessions

`crannog checkout -d` does steps 1 to 6, with the same questions. Then it
registers the session, starts the command in the background, says that the
crannog runs in the background, how to stop it and the host name to
connect to over the [SSH causeway](ssh.md), and exits with 0. It
does not wait for the command and stops nothing.

- The command is the one after `--`. Without one, the session runs
  `tail -f /dev/null`, which only waits, not `session.command`.
- It runs like any session: as `agent` in the agent's login shell in the
  repository. It has no terminal and no input, and its output is
  discarded.
- On the host, `container exec` runs it in a process session of its own, so
  it keeps running when crannog has returned and the terminal is closed. It
  holds the session file: the session counts in [list](list.md), and the
  crannog and its remote stay until the session ends.
- [stop](stop.md), a rebuild and [destroy](destroy.md) end it like any
  session.
- If the command ends by itself, the crannog keeps running without a
  session until the next crannog command in the repository stops it (step
  1).
- If `container exec` cannot be started, crannog removes the session and
  stops the crannog if no other session runs.
