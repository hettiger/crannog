# 0027. CLI commands

- **Status:** Accepted
- **Date:** 2026-11-01

## Context

crannog needs commands for starting sessions, applying setup changes,
destroying crannogs, handling presets, bringing an agent's work home and
reaching a crannog from tools on the host. The command set should stay small: what crannog can decide from
the state, it does without a command.

## Decision

- **Style:** Cobra subcommands, nested only where several commands belong
  together (`crannog preset list`).
- **Commands:**

  | Command | Does |
  | ------- | ---- |
  | `crannog checkout [branch] [-- command...]` | Opens a session in the crannog of `branch` |
  | `crannog checkout -d [branch] [-- command...]` | Starts a detached session and returns |
  | `crannog apply [branch]` | Applies changes to `.crannog/` without opening a session |
  | `crannog stop [branch]` | Ends the sessions of the crannog and stops it |
  | `crannog destroy [branch]` | Destroys the crannog |
  | `crannog list` | Lists the repository's crannogs: start branch, status, sessions |
  | `crannog merge [branch]` | Fast-forwards `branch` to the branch of the same name in its running crannog |
  | `crannog push [branch]` | Does `merge`, then pushes `branch` where `git push` would push it |
  | `crannog refresh [branch \| -a]` | Updates the running crannog of `branch`, or all running ones, with the user's branches and tags |
  | `crannog ssh [branch] [-- command...]` | Opens a shell over SSH in the running crannog of `branch`, or runs a command there |
  | `crannog ssh [branch] -H` / `-p` / `-Hp` [`-c`] | Prints the crannog's SSH host, the repository's path in it, or `<host>:<path>`; copies it to the clipboard |
  | `crannog open https\|http [branch] [-p <port>]` | Opens the running crannog of `branch` in the browser |
  | `crannog open zed [branch]` | Opens the repository in the running crannog of `branch` in Zed |
  | `crannog open mysql\|postgres [branch] [-p <port>]` | Opens the database server in the running crannog of `branch` in a database client |
  | `crannog url <scheme> [branch] [-p <port>] [-c]` | Prints the URL `open` opens; copies it to the clipboard |
  | `crannog paste [branch]` | Copies the files or the image on the clipboard into the running crannog of `branch` and puts their paths there on the clipboard ([ADR 0037](0037-paste-causeway.md)) |
  | `crannog preset publish [name]` | Writes a preset to `.crannog/` |
  | `crannog preset add [name]` | Saves the repository's `.crannog/` as a user preset |
  | `crannog preset list` | Lists all presets, bundled and user |
  | `crannog preset inspect [name]` | Prints the path of a user preset |
  | `crannog preset remove [name]` | Removes a user preset |
  | `crannog secret set <name> [-g \| -r \| -c [branch]]` | Sets a secret the proxy adds to requests ([ADR 0033](0033-proxy-secrets.md)) |
  | `crannog secret unset <name> [-a [branch] \| -g \| -r \| -c [branch]]` | Unsets a secret |
  | `crannog secret list [name \| -c [branch]]` | Lists the secrets that apply here, or where one is set |
  | `crannog config list` | Lists the keys of the global configuration with their values, defaults marked ([ADR 0023](0023-repository-configuration.md)) |
  | `crannog config get <key>` | Prints the value of a key |
  | `crannog config set <key> <value>` | Sets a key |
  | `crannog config unset <key>` | Unsets a key, so that it has its default |

- **`[branch]`** defaults to the checked-out branch and must be a local
  branch (`refs/heads/<branch>`). `stop` and `destroy` also accept the start
  branch of a crannog whose branch was deleted.
- **`checkout`** builds the crannog if it does not exist, starts it if it is
  stopped, and opens a session running `session.command` or the command
  after `--`, e.g. `crannog checkout feature/x -- zsh`. crannog quotes each
  argument after `--` for the shell, so the login shell runs exactly these
  arguments: `-- claude -p "say hi"` passes `say hi` as one argument. The
  session's exit code becomes crannog's exit code.
- **`checkout -d`** (`--detach`), like `docker compose up -d`, does the
  same, but starts a detached session
  ([ADR 0019](0019-sessions-and-auto-stop.md)) and returns. Without a
  command after `--` the session only waits.
- **`ssh`** runs the system `ssh` with the user's SSH configuration, like
  every tool on the host ([ADR 0032](0032-ssh-causeway.md)). For the user
  it works like a session: the agent's login shell in the repository, or
  the command after `--`, quoted like `checkout`'s; ssh's exit code becomes
  crannog's. It is no session: it never starts the crannog and does not
  keep it running. `--host` (`-H`), `--path` (`-p`) and both together
  (`-Hp`, `--hostpath`) print the SSH host, the path of the repository in
  the crannog and `<host>:<path>` for other tools and scripts (scp,
  rsync, editors connected by hand); they only need the crannog to
  exist. `--copy` (`-c`, e.g. `-cHp`) also puts it on the clipboard. `-h` stays the help, as
  in every command.
- **`open <scheme>`** opens a running crannog on the host, only through
  URLs that macOS hands to an app (`/usr/bin/open`). The scheme is a
  subcommand: `https` and `http` open the browser at the crannog's
  address on its internal network, which the Mac reaches, `zed` the
  repository in Zed (`zed://ssh/…`, needs the `Include` in
  `~/.ssh/config`), `mysql` and `postgres` a database client
  (`mysql://root@…:3306`, `postgres://postgres@…:5432`). `--port`/`-p`
  chooses another port, for every scheme with one (not `zed`). Before
  the browser or the database client opens, crannog checks that
  something accepts a TCP connection there and fails otherwise; the
  server is the setup's business. Before Zed opens, it checks what
  `ssh` checks. `open` says what it opened, with crannog's messages.
- **Schemes are named after the URL scheme** that crannog opens; new
  targets follow this convention. The scheme comes first, then the
  branch (`crannog open zed feature/x`), which defaults to the
  checked-out one for every scheme: each crannog has its own servers.
  The scheme is required: `open` and `url` without one show their help
  with the list of schemes.
- **`url <scheme>`** prints the URL `open` would open, the raw URL on
  stdout, for pipes and subshells (`curl "$(crannog url https)/health"`);
  `--copy`/`-c` also puts it on the clipboard. It checks only what the
  URL is built from: `https`, `http`, `mysql` and `postgres` need the
  crannog to run, for its address, but nothing has to answer; `zed`
  needs only the crannog to exist, not the `Include`.
- **Databases by a fixed convention:** `mysql` and `postgres` connect
  as the server's superuser without a password, MySQL's `root` and
  PostgreSQL's `postgres`, which exists without setup. The managed
  instructions block ([ADR 0029](0029-managed-instructions-block.md))
  tells agents to set up database servers that way, whenever they add one
  to the setup, and to keep them so when they check or restart them:
  default port, all addresses, that user without a password. Only the Mac reaches the
  crannog's address, so a database open to it is acceptable for
  development. The URL names no database; the client shows them all.
  Tools without such a URL are connected by hand with `ssh --host`.
  There are no commands to close a tool: that is done in
  the tool.
- **`merge`** fetches the branches of the running crannog of `branch`
  and fast-forwards `branch` to the crannog's branch of the same name,
  never more: it creates no merge commit and does not rebase; diverged
  branches are the user's to resolve with git. If `branch` is checked
  out in the current worktree, `git merge --ff-only` also updates its
  files; otherwise only the branch moves, and git refuses a branch that
  is checked out in another worktree.
- **`push`** finds the remote `git push` would push `branch` to: its
  push remote (`branch.<branch>.pushRemote`, `remote.pushDefault`), as
  in a fork, or the remote of its upstream. Then it does `merge` and
  pushes `branch` there under its own name, never with force. Like
  `git push` by default (`push.default=simple`), it refuses if the
  upstream on that remote has another name. Without a push remote and
  an upstream it changes nothing; crannog never sets either
  ([ADR 0015](0015-git-causeway.md)).
- **`refresh`** updates the running crannog of `branch` with the user's
  local branches as `origin/*` and their tags, also while sessions run
  ([ADR 0015](0015-git-causeway.md)); `-a` (`--all`) does it for every
  running crannog of the repository and goes on after a failure. It
  never starts a crannog: for a stopped one it says that the next
  `checkout` refreshes it, which is no error. It is the counterpart of
  `merge`: `merge` and `push` bring the agent's work out, `refresh`
  brings the user's state in, as `apply` brings the setup.
- **`stop`** asks nothing. Stopping a crannog after its last session stays
  implicit.
- **Setup changes:** `checkout` and `apply` compare the setup with the
  crannog's and ask for a setup approval
  ([ADR 0024](0024-setup-approval.md)) or a confirmation before a rebuild
  ([ADR 0022](0022-rebuilds.md)); declining aborts.
- **`destroy`** asks for confirmation
  ([ADR 0015](0015-git-causeway.md)), also saying how many running sessions
  end.
- **`preset publish`** asks before replacing an existing `.crannog/`.
- **Help, version, hidden commands:** `-h`/`--help` on every command,
  `-v`/`--version` on `crannog`; no `version` command. `help`,
  `completion` and `man` work but are hidden from the command list, to
  keep it short.
- **Completion:** Cobra's `completion` command. A command's first argument
  completes to what can work there: `checkout` to the local branches,
  `apply`, `stop`, `destroy`, `merge`, `push`, `refresh`, `ssh`, `paste` and the
  scheme subcommands of `open` and `url` to the start branches of the
  repository's crannogs, running or not, `preset publish` to the
  preset names, `secret` to the names of the secrets and after `-c` or
  `-a` to the start branches, `config get` and `config set` to the keys
  of the global configuration and `config unset` to the keys set. Completion is fast and has no side effects
  beyond opening `~/.crannog` (which creates the empty directory) and, for
  secret names, unlocking crannog's keychain, which is harmless
  ([ADR 0033](0033-proxy-secrets.md)): it never repairs,
  never prompts and never queries the runtime; an error offers nothing.
  `open` and `url` complete to the schemes. After the first argument,
  except the branch of `secret set` and `secret unset`, and after `--`
  it offers nothing, not even files;
  commands without arguments offer nothing either. The exception is
  fang's hidden `man` command, which crannog cannot configure: it offers
  files.
- **Interaction:** crannog allocates a terminal, asks questions and shows
  spinners only if stdin and stdout are terminals and it runs in the
  terminal's foreground (a job in the background would be stopped).
  Otherwise, a needed approval is an error,
  a confirmation is an error unless `--yes` is given, and the warning about
  a second session is printed without asking. `--yes` answers
  confirmations, never approvals. Commands that take a preset name show a
  picker if it is omitted.
- **Not commands:** building and rebuilding a crannog (implicit), running a
  non-interactive command (`checkout -- ...`), editing the
  allowlist and opening the proxy (`iron-proxy.yaml`, e.g. `warn: true`, then
  `apply`).

## Alternatives

- **`preset:publish` style names:** work against Cobra's help and
  completion.
- **Separate build and rebuild commands:** `checkout` and `apply` know when
  either is needed.
- **A separate `exec` command for scripts:** needs the same rules as
  `checkout`.
- **Joining the arguments after `--` with spaces, like ssh:** `-p "say hi"`
  would arrive as two arguments.
- **Remote-tracking refs as `[branch]`:** unclear what the start branch is.
- **`merge` and `push` as `git fetch --all`, `git merge --ff-only` and
  `git push origin`:** fetching every remote reaches the network for
  nothing, and `git push origin` pushes what `push.default` and the
  checked-out branch say, not necessarily `branch`.
- **`update` as the name of `refresh`:** reads like applying setup
  changes, which `apply` does, or like updating crannog itself.
- **`sync` as the name of `refresh`:** sounds like both directions.
- **`push` for refreshing, with `merge --push` for today's `push`:**
  `push` would no longer mean what `git push` means, pushing to the
  upstream, and pushing into a crannog suggests that the branches arrive
  as branches there, not as `origin/*`.
- **`push` always to the upstream:** in a fork, the upstream is the
  original repository; a user who may write there would publish the
  agent's branch in the wrong place.
- **`push` to the upstream's branch when it has another name**, as
  `push.default=upstream` does: a feature branch created from
  `origin/main` tracks `main`, and the agent's work would land on `main`
  without review. Following `push.default` would mean reimplementing
  each of its modes for one rarely wanted case.
- **`merge` with a merge commit or a rebase when the branches diverged:**
  crannog would make commits of its own in the user's branch.
- **Tools under `ssh` (`crannog ssh zed`):** would show that they need SSH,
  but `crannog ssh <branch>` could not reach a branch named like a tool.
- **A command group per tool (`crannog rex connect`):** one more top-level
  command for every tool.
- **`use <tool>` with a subcommand per tool (`use zed`, `use rex`,
  `use phpstorm`):** crannog runs in Seatbelt
  ([ADR 0030](0030-seatbelt.md)), so it can only hand URLs to apps. Rex
  has no such URL (`rex hosts add` from crannog did not show the host in
  Rex's window), and JetBrains' Gateway link opens only an IDE that is
  already installed in the crannog. Printing the host serves every tool.
- **Zed's command line tool `zed` for `open zed`:** it starts Zed in a
  way that fails in any sandbox, Seatbelt too. `open zed` opens Zed's
  URL with macOS's `open` instead.
- **Flags for the target of `open` (`--zed`, `--insecure`, `--mysql`,
  `--postgres`):** they partly excluded each other, and `--port` did not
  apply to `--zed`. Subcommands give each scheme only its flags.
- **`https` as the default scheme:** `crannog open zed` would be
  ambiguous for a branch named `zed`, as `crannog ssh zed` would be.
- **The branch as a flag:** everywhere else it is an argument.
- **A flag on `open` that only prints the URL:** `open --no-open`
  contradicts itself; the output of `--dry-run` would be the result,
  not a preview, and `-d` means detached in `checkout`; `--print`/`-P`
  sits too close to `-p`. `url` costs one more top-level command.
- **Printing instead of opening when stdout is not a terminal:**
  invisible; `crannog open https | tee log` would stop opening.
- **Flags for a database's user and password (e.g. Laravel Sail's
  `sail:password`):** `open mysql` would need them on every call, and a
  password would end up in the URL and the shell's history. A setup can
  create other users next to the convention's.
- **`pgsql` (Laravel's name):** `postgres` matches the URL scheme.
- **`root` for PostgreSQL too:** PostgreSQL has no such user; the setup
  would have to create it.
- **Opening the browser without checking for a server:** the browser
  would show its own error page or wait, without saying why.
- **Completing only running crannogs for `stop`, `merge`, `push`,
  `refresh`, `ssh`, `open` and `url`:** every Tab would ask the runtime; a
  stopped crannog is rare there, and the command reports it when it runs.
- **Commands for domains or opening the proxy:** `iron-proxy.yaml` can do
  more than a domain list, and changing it from a command would mean editing
  iron-proxy's format.
- **`forget` for removing a secret:** reads as if crannog only lost track
  of it; `unset` is the counterpart of `set`, as in shells.
- **Entering the crannog with its old setup after declining an approval:**
  hides that the setup on the host differs from the crannog's.

## Consequences

- Day-to-day use is `crannog checkout` and `crannog merge` or
  `crannog push`, with `crannog refresh` when the agent needs the user's
  newer state; plain git works as well.
- Scripts and loops can run agents non-interactively through `checkout`;
  shell syntax needs an explicit shell, e.g.
  `crannog checkout -- sh -c 'echo $HOME'`.
- Opening the proxy changes a file in the repository that must not be
  committed by accident; the next approval diff shows it.
- Cleanup beyond `destroy` is not covered yet.
