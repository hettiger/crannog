# crannog

crannog lets coding agents work autonomously in sandboxes.

Like its namesake, an island dwelling in a lake, a crannog is isolated from
its surroundings. Each crannog runs in its own lightweight VM. The only ways
in and out are causeways you control:

| Causeway | What passes |
| -------- | ----------- |
| **git** | Your branches go in, the agent's commits come out. Nothing else of your repository or your Mac is inside. |
| **Network proxy** | [iron-proxy](https://iron.sh) allows only the domains you list, plus services on your Mac that listen on `0.0.0.0`. It adds your secrets to requests, so tokens never enter the crannog: the agent only sees placeholders. |
| **Paste** | Files or an image from your Mac's clipboard, when you run `crannog paste`. |
| **SSH** (optional) | Editors and other tools on your Mac reach the crannog. |
| **Mounts** (optional) | Directories you decide to share. |

Claude Code, Codex, OpenCode and Pi come preinstalled, share their logins
across crannogs and can call each other. They run without permission
prompts: the crannog is the security boundary.

> **Status:** proof of concept. Expect rough edges and breaking changes.

## Requirements

- macOS 26 or later on Apple Silicon
- [Apple Containers](https://github.com/apple/container): the `container`
  CLI; run `container system start` once
- git
- [Go](https://go.dev/dl/), to build crannog
- Xcode Command Line Tools (`xcode-select --install`), to build
  `crannog-macos`, which reads the clipboard for `crannog paste`
- `tar` in the crannog's image, for `crannog paste` (the default image
  has it)

## Installation

```sh
curl -fsSL https://raw.githubusercontent.com/hettiger/crannog/main/install.sh | bash
```

This builds `crannog` and its helpers with `go install`, links them into
`/usr/local/bin` (asking for `sudo` if needed), installs the man page and
adds the password of crannog's keychain for secrets to your login
keychain. Run it again to update.

> From a checkout, `make install` installs the checkout's code. Details:
> [install](docs/features/install.md).

### Before the first session: Claude Code's token

**Without this step, Claude Code fails as unauthorized.** Its token
stays out of the crannogs: the proxy swaps a placeholder for it. Set it
once for all crannogs:

```sh
crannog checkout -- zsh                        # a shell in a crannog: run claude setup-token, copy the token
crannog secret set claude-subscription-token   # on your Mac: paste the token
```

To log in with `/login` instead, write the default setup to the
repository with `crannog preset publish default` and remove
`CLAUDE_CODE_OAUTH_TOKEN` from `.crannog/config.yml`.

## Optional extras

Nice to have, not needed to get started. In `~/.zshrc`:

```sh
autoload -U compinit && compinit   # if completion is not enabled yet
source <(crannog completion zsh)   # completes commands, branches, presets, secrets
alias cg=crannog                   # a shorter name; completion works for it too
```

`crannog completion --help` shows bash, fish and PowerShell. `man crannog`
documents every command.

## Usage

A typical workflow, in any git repository:

```sh
git switch -c feature/login        # a branch for the task
git push -u origin feature/login   # once, so that crannog push knows where to push

crannog checkout                   # a session: the agent works and commits
```

In a second terminal, while the session runs:

```sh
crannog paste     # copied a screenshot? Cmd+V in the agent pastes its path
crannog merge     # fast-forward feature/login to the agent's commits
crannog push      # merge, then push to origin
crannog refresh   # bring your new commits into the crannog, as origin/*
```

The first `checkout` builds the crannog, which takes a few minutes. When
the last session ends, the crannog stops; the next `checkout` starts it
again. `crannog checkout -d` keeps it running in the background instead,
until `crannog stop`.

### Commands

| Command | Description |
| ------- | ----------- |
| `apply [branch]` | Apply .crannog/ setup changes |
| `checkout [branch]` | Start a session in a crannog |
| `config` | Manage global configuration |
| `destroy [branch]` | Destroy the crannog of a branch |
| `list` | List the crannogs of this repository |
| `merge [branch]` | Fast-forward branch to its crannog |
| `open` | Open crannog URL in an app |
| `paste [branch]` | Paste the clipboard into a crannog |
| `preset` | Manage presets |
| `push [branch]` | Merge and push branch |
| `refresh [branch]` | Update crannog with your branches |
| `secret` | Manage proxy secrets |
| `ssh [branch]` | Connect to a crannog with SSH |
| `stop [branch]` | Stop the crannog of a branch |
| `url` | Print crannog URLs for scripts |

`crannog <command> --help` shows a command's flags and examples.

### Tools on your Mac

Add this line at the top of `~/.ssh/config` once (crannog never edits
`~/.ssh` itself):

```
Include ~/.crannog/ssh/config
```

Then, while a crannog runs:

```sh
crannog ssh                         # a shell in the crannog
crannog open zed                    # the repository in Zed
crannog open http -p 8080           # a server in the crannog in your browser
crannog open mysql                  # its database in a database client
curl -s "$(crannog url https)/health"
```

More in [SSH causeway](docs/features/ssh.md) (Zed, JetBrains IDEs, Rex),
[open](docs/features/open.md) and [url](docs/features/url.md).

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
setup:

```sh
crannog preset publish default
git add .crannog && git commit -m "Add crannog setup"
crannog checkout
```

Then tell the agent, for example: _"Adapt the crannog setup to this
project: it needs PHP 8.4, Composer and MySQL. If it makes sense, install
Podman and build the image to check that everything works."_ Building
the image itself lets the agent get it right the first time. When it is
done, while the session still runs:

```sh
crannog merge   # bring the agent's commits home
crannog apply   # review the diff, approve it, rebuild the crannog
```

The agent asks you for domains the proxy does not allow yet, e.g. the
registry Podman pulls base images from.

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
