# Glossary

Agreed terms used throughout crannog: in code, docs, and discussions.
Entries are sorted alphabetically.

<!--
Entry format:

## Term

Definition in one or two sentences.

- **Not to be confused with:** related term (optional)
- **In code:** identifier(s) used for this concept (optional)
-->

## ADR

Architecture Decision Record. A short document in `docs/decisions/` that
records one significant decision, its context, and its consequences.

## Agent

A coding agent (e.g. Claude Code, Codex, OpenCode, Pi) that works
autonomously inside a crannog. Several agents can be installed in one
crannog and call each other.

## Agent home

The directory `~/.crannog/agents/<agent>` on the host, shared by all crannogs.
It holds what the agent otherwise keeps in the user's home: login, settings,
history.

- **Not to be confused with:** the user's own agent configuration (e.g.
  `~/.claude` on the host), which crannog does not touch

## Anchor

A directory crannog opens as the root of all file access below it: the
crannog home, a worktree's `.crannog/`, or a temporary directory crannog
created ([ADR 0013](decisions/0013-host-file-access.md)).

- **In code:** package `hostfs`

## Approved setup

A setup the user approved, or a preset crannog used, stored by its setup
hash in `~/.crannog/repositories/<id>/approved/<sha256>/`. Crannogs are built
only from approved setups.

- **Not to be confused with:** setup approval, the user's agreement that
  makes a setup an approved setup
- **In code:** `setup.Store`

## Branch slug

The identifier crannog derives from a start branch: the cleaned branch name
and a hash of it. Used internally for runtime names, the remote and the host
directory; users never type it.

- **In code:** `BranchSlug`

## Causeway

A connection between the host and a crannog, configured and controlled by the
user. Causeways are the only way into and out of a crannog. Kinds: git
causeway, proxy causeway, mount causeway, SSH causeway, paste causeway.

- **Not to be confused with:** bridge (not used as a term)

## Confirmation

A yes/no question crannog asks before an action whose consequences the user
might not expect, e.g. destroying a crannog, replacing `.crannog/` or ending
running sessions. It never decides which setup a crannog uses. `--yes`
answers it with yes; without a terminal and without `--yes` it is an error.

- **Not to be confused with:** setup approval
- **In code:** `ui.UI.AskConfirmation`

## Crannog

An isolated sandbox in which an agent works. Reachable only via causeways.

- **Not to be confused with:** crannog, the CLI (written in lowercase)

## Crannog home

The directory `~/.crannog` on the host, created by crannog for the user. It
holds crannog's state per repository and crannog, the user's presets and
the agent homes.

- **Not to be confused with:** the user's home directory, or an agent home
  within it
- **In code:** `home.CrannogHome`, `hostfs.OpenCrannogHome`

## Crannog's keychain

The keychain `~/.crannog/secrets/crannog-secrets.keychain-db` that holds
the secrets on the host, outside the user's keychain search list. crannog unlocks it with a
random password kept in the login keychain
([ADR 0033](decisions/0033-proxy-secrets.md)).

- **Not to be confused with:** the item "crannog keychain" in the login
  keychain, which holds only that password
- **In code:** `crannog.Keychain`, package `keychain`

## Detached session

A session without a terminal that keeps running after `crannog checkout -d`
has returned. It only waits, or runs the command after `--`. It ends when
its command ends, or with `crannog stop`, a rebuild or `destroy`.

## Git causeway

The causeway through which code enters a crannog and the agent's results
(commits, branches) leave it. Every crannog has one.

## Global configuration

Settings of the user's Mac that apply to all repositories, such as the
[network pool](#network-pool), set with `crannog config`. Unlike a setup,
it is not versioned and needs no approval.

- **Not to be confused with:** setup, a repository's `.crannog/`
- **In code:** package `globalconfig`; its file is `home.GlobalConfig`

## Managed instructions block

The block between `<!-- crannog:begin -->` and `<!-- crannog:end -->` in each
agent's global instruction file in the agent home. It explains the crannog
to the agent; crannog replaces it whenever a session starts.

- **Not to be confused with:** the rest of the instruction file, which is
  the user's and which crannog leaves alone
- **In code:** `instructions.ManagedBlock`

## Mount causeway

An optional causeway that mounts a volume from the host into a crannog.

## Network pool

The private IPv4 range, `network.pool` in the global configuration, from
which each crannog's network gets a `/29` subnet
([ADR 0036](decisions/0036-network-subnets.md)).

- **In code:** `globalconfig.NetworkPool`, `globalconfig.Config.NetworkPool`,
  package `subnet`

## Paste causeway

The causeway that copies files, folders or an image from the Mac's
clipboard into a running crannog when the user runs `crannog paste`. One
way only: nothing passes from the crannog to the host.

- **In code:** `crannog paste` (`Manager.Paste`), `pasteScript`,
  `crannog-macos pasteboard read` (package `macos`), package `tar`

## Preset

A named template for a repository's `.crannog/` directory. crannog ships a
`default` preset and uses it for repositories without `.crannog/`; users can
add their own in `~/.crannog/presets/<name>/`.

- **Not to be confused with:** a repository's own `.crannog/`, which may
  start from a preset but is then versioned with the repository
- **In code:** `Preset`

## Proxy causeway

The causeway through which a crannog reaches the network: a proxy that
allows only listed domains and injects credentials. Every crannog has one.

## Readiness marker

`/tmp/ready` in a crannog, holding the boot id of the current start once the
image's entrypoint has prepared the crannog. crannog waits for it before it
runs a session.

- **In code:** `readyMarker`

## Refresh

Updating a crannog with the current state of the user's repository: local
branches as `origin/*`, the `origin/*` of deleted branches removed, the
user's tags added or overwritten. The crannog's own branches and its tags
of other names stay as they are.
`crannog checkout` refreshes when no session runs, `crannog refresh` on
request.

- **Not to be confused with:** the initial transfer when a crannog is built
- **In code:** `Refresh`, `RefreshCrannog`

## Repository

The user's git repository on the host from which crannogs are built. All of
its git worktrees count as one repository. Its configuration lives in
`.crannog/`; crannog keeps its state about it in
`~/.crannog/repositories/<id>/`.

- **Not to be confused with:** the copy of the repository inside a crannog
  (on the crannog's volume)
- **In code:** `Repository`

## Seatbelt

The macOS sandbox crannog and git-remote-crannog confine themselves with:
they can write files only in the anchors, the current worktree, the git
directory and the runtime's builder directory ([ADR 0030](decisions/0030-seatbelt.md)).

- **Not to be confused with:** a crannog, the sandbox an agent works in
- **In code:** package `seatbelt`

## Secret

A value the proxy adds to requests in place of a placeholder, e.g. a
token. Set globally, per repository or per crannog with `crannog secret`;
a crannog uses the most specific one. Never inside a crannog
([ADR 0033](decisions/0033-proxy-secrets.md)).

- **Not to be confused with:** an agent's own login, which the agent keeps
  in its agent home
- **In code:** package `secret`, `crannog.SetSecret`

## Secret level

Where a secret is set: globally, for a repository or for a crannog. A
crannog uses the secret from the most specific secret level that has it.

- **In code:** `secret.Level`, its kind `secret.Kind`

## Session

A process the user starts in a crannog with `crannog checkout`: usually an
interactive agent, also a shell or a non-interactive command. A crannog runs
while it has sessions. What a session runs by default is configured in
`.crannog/config.yml`. A [detached session](#detached-session) runs in the
background.

- **Not to be confused with:** an agent's own sessions (conversations it
  stores, e.g. for resuming)

## Setup

The content of a `.crannog/` directory: `config.yml`, `iron-proxy.yaml` and
`container/`, from a working tree, a commit or a preset. A crannog uses one
setup at a time.

- **Not to be confused with:** preset, a template a setup can come from
- **In code:** `setup.Setup`

## Setup approval

The user's agreement to use a setup, i.e. a content of `.crannog/`, in
crannogs, given after seeing a diff. Each content is approved once; crannog
keeps approved setups in `approved/<sha256>/`. `--yes` never skips a setup
approval. Short: approval.

- **Not to be confused with:** confirmation; an agent's own approvals or
  permission prompts
- **In code:** `ui.UI.AskSetupApproval`

## Setup hash

The sha256 over a setup's files: paths, contents and executable bits. It
identifies approved setups. The image name uses the same hash computed over
`container/` alone (`crannog-<hash12>`).

- **In code:** `Setup.Hash`

## Shared directory

A directory per repository on the host,
`~/.crannog/repositories/<id>/shared`, for all crannogs of the repository
to share files. crannog creates it and never reads or writes in it; the
default preset mounts it at `/shared`
([ADR 0035](decisions/0035-shared-directory.md)).

- **Not to be confused with:** the agent home, which the crannogs of all
  repositories share
- **In code:** `CRANNOG_SHARED_DIR` (`config.SharedDir`), `home.SharedPath`

## SSH causeway

An optional causeway through which SSH-based tools on the host (IDEs,
terminal multiplexers, `ssh`) reach a crannog. It runs over
`container exec` without a network port; the user enables it by including
`~/.crannog/ssh/config` in their SSH configuration or copying entries from
it.

- **Not to be confused with:** a session; an SSH connection does not keep
  a crannog running
- **In code:** `crannog ssh-proxy`, `prepareSSH`, `SSHProxy`, `crannog ssh`
  (`Manager.SSH`), package `openssh`, `crannog open zed` (`Manager.Open`), `crannog ssh --host` (`Manager.SSHAddress`)

## Start branch

The branch of the user's repository a crannog is built from and identified
by. A repository has at most one crannog per start branch. It is checked out
in the crannog; the agent may create further branches there.

- **In code:** `StartBranch`

## User

The human who sets up crannogs and controls their causeways.
