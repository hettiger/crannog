# crannog

crannog lets coding agents work autonomously in sandboxes.

Like its namesake, an island dwelling in a lake, a crannog is isolated from
its surroundings. Each crannog runs in its own microVM. The only ways
in and out are causeways you control:

- **git:** your branches go in, the agent's commits come out.
- **Network proxy:** [iron-proxy](https://iron.sh) allows only the domains
  you list and adds your tokens to requests, so they never enter the
  crannog.
- **Paste:** files and images from your Mac's clipboard.
- **SSH** and **mounts**, optionally.

Claude Code, Codex, OpenCode and Pi come preinstalled, share their logins
across crannogs and can call each other. They run without permission
prompts: the crannog is the security boundary.

> **Status:** proof of concept. Expect rough edges and breaking changes.

## Requirements

- macOS 26 or later on Apple Silicon
- [Apple Containers](https://github.com/apple/container)
- Xcode Command Line Tools, which include git (`xcode-select --install`)
- [Go](https://go.dev/dl/)

## Installation

```sh
curl -fsSL https://raw.githubusercontent.com/hettiger/crannog/main/install.sh | bash
```

This builds crannog with `go install`, links it into `/usr/local/bin`
(asking for `sudo` if needed), installs the man page and adds an item to
your login keychain that crannog needs to store tokens.

> From a checkout, `make install` installs the checkout's code. Details:
> [install](docs/features/install.md).

### Logging in

Claude Code works out of the box: log in with `/login` in the first
session, and all crannogs share the login.

To skip the login, give the proxy your subscription token instead. It
stays out of the crannogs: the proxy swaps a placeholder for it. Create
the token in a crannog:

```sh
crannog checkout -- zsh   # a shell in a crannog instead of Claude Code
claude setup-token        # log in, copy the token it prints, then exit the shell
```

Then set it once for all crannogs, on your Mac:

```sh
crannog secret set claude-subscription-token   # paste the token
```

New crannogs get the placeholder right away, existing ones with
`crannog apply` or their next `checkout` when no session runs, which
rebuild them. An OpenAI API key, e.g. for Codex, works the same way as
the secret `openai-api-key`.

### Optional extras

Nice to have, not needed to get started. In `~/.zshrc`:

```sh
autoload -U compinit && compinit   # if completion is not enabled yet
source <(crannog completion zsh)   # completes commands, branches, presets, secrets
alias cg=crannog                   # a shorter name; completion works for it too
```

`crannog completion --help` shows bash and fish. `man crannog`
documents every command.

## Updating

Run the [installation](#installation) command again.

## Usage

A typical workflow, in any git repository:

```sh
git switch -c feature/login        # a branch for the task
git push -u origin feature/login   # once, so that crannog push knows where to push
crannog checkout                   # a session with Claude Code in the crannog of feature/login
```

Each branch gets its own crannog. A session can run any command:

```sh
crannog checkout -- codex --yolo   # Codex instead
crannog checkout -- zsh            # a shell
crannog checkout feature/x         # the crannog of another branch
crannog checkout -d                # keep the crannog running in the background
```

The first `checkout` builds the crannog, which takes a few minutes. A
crannog runs as long as one of its sessions does, or until `crannog stop`
after `-d`; the next `checkout` starts it again, with the agent's work
where it left it.

While a crannog runs, it is a git remote of your repository,
`crannog-<slug>`: `git fetch`, `git log` and git GUIs see the agent's
branches. In a second terminal, while the session runs:

```sh
crannog merge   # fast-forward your feature/login to the agent's
crannog push    # merge, then push feature/login to origin
crannog paste   # copied a screenshot, files or folders? Cmd+V in the agent pastes their paths
```

`crannog refresh` gives the agent the current state of your branches, e.g.
after you merged a pull request into `main`: they arrive as `origin/*`, as
after a `git fetch`, and the agent can merge or rebase onto them. The
agent's own branches stay as they are. `checkout` refreshes by itself
when no session runs.

### Commands

| Command | Description |
| ------- | ----------- |
| `apply` | Apply .crannog/ setup changes |
| `checkout` | Start a session in a crannog |
| `config` | Manage global configuration |
| `destroy` | Destroy the crannog of a branch |
| `list` | List the crannogs of this repository |
| `merge` | Fast-forward branch to its crannog |
| `open` | Open crannog URL in an app |
| `paste` | Paste the clipboard into a crannog |
| `preset` | Manage presets |
| `push` | Merge and push branch |
| `refresh` | Update crannog with your branches |
| `secret` | Manage proxy secrets |
| `ssh` | Connect to a crannog with SSH |
| `stop` | Stop the crannog of a branch |
| `url` | Print crannog URLs for scripts |

Most commands take a branch, by default the checked-out one.
`crannog <command> --help` shows a command's flags and examples,
`crannog --version` the installed version.

### Tools on your Mac

Your browser, database client and scripts reach servers in a running
crannog at its address:

```sh
crannog open http -p 8080   # a server in the crannog in your browser
crannog open mysql          # its database server in a database client
curl -s "$(crannog url https)/health"
```

`crannog ssh`, `crannog open zed`, `scp` and other SSH-based tools need
the SSH causeway: an OpenSSH server in the crannog's image (the default
image has one) and this line at the top of `~/.ssh/config`, once (crannog
never edits `~/.ssh` itself):

```
Include ~/.crannog/ssh/config
```

```sh
crannog ssh                 # a shell in the crannog
crannog open zed            # the repository in Zed
scp notes.txt "$(crannog ssh -Hp)/"
```

More in [SSH causeway](docs/features/ssh.md), [open](docs/features/open.md)
and [url](docs/features/url.md).

## Configuration

A repository configures its crannogs in `.crannog/`:

| File | Configures |
| ---- | ---------- |
| `config.yml` | Session command, resources, proxy image, environment, mounts |
| `iron-proxy.yaml` | The proxy: allowlist, secrets |
| `container/` | The image's build context |

Without `.crannog/`, crannog uses the bundled preset `default`.
`crannog preset publish default` writes it to the repository as a
starting point. crannog only uses a setup you approved: when `.crannog/`
changes, also by the agent, it shows the diff and asks first.

### Let the agent build the setup

Tell an agent in a crannog what your project needs and let it build the
setup. Start from the default setup, with the proxy open: `warn: true`
in `.crannog/iron-proxy.yaml` lets requests to unlisted domains pass
instead of failing.

```sh
crannog preset publish default
# in .crannog/iron-proxy.yaml: warn: true
git add .crannog && git commit -m "Add crannog setup"
crannog checkout
```

Then tell the agent, for example: _"Adapt the crannog setup to this
project: it needs PHP 8.4, Composer and MySQL. If it makes sense, install
Podman and build the image to check that everything works. Keep track of
the domains you need, add them to the allowlist and set `warn: false`
when you are done."_ Building the image itself lets the agent get it
right the first time. When it is done, while the session still runs:

```sh
crannog merge   # bring the agent's commits home
crannog apply   # review the diff, approve it, rebuild the crannog
```

### Global configuration

Settings for all repositories are set with
[`crannog config`](docs/features/config.md). For now that is
`network.pool`, the range the crannogs' networks get their subnets from
(`10.231.0.0/16`). Change it if it collides with a network of your Mac,
e.g. a VPN: `crannog config set network.pool 192.168.200.0/24`.

## Documentation

[`docs/`](docs/README.md) holds the glossary, the architecture decisions,
the features and the use cases.

## License

[MIT](LICENSE)
