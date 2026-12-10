# Features

One file per feature (`short-name.md`), listed here.

| Feature                                       | Status      | Use cases                                          | Summary                                         |
| --------------------------------------------- | ----------- | -------------------------------------------------- | ----------------------------------------------- |
| [apply](apply.md)                             | Implemented | [autonomous-agent](../use-cases/autonomous-agent.md) | Apply changes to `.crannog/` without a session  |
| [checkout](checkout.md)                       | Implemented | [autonomous-agent](../use-cases/autonomous-agent.md) | Open a session in the crannog of a branch       |
| [CLI](cli.md)                                 | Implemented | –                                                  | Help, `--version`, messages, errors, hidden `completion` and `man` |
| [config](config.md)                           | Implemented | [autonomous-agent](../use-cases/autonomous-agent.md) | List, get, set and unset the global configuration, e.g. the network pool |
| [default preset](default-preset.md)           | Implemented | [autonomous-agent](../use-cases/autonomous-agent.md) | The bundled `.crannog/` for any repository      |
| [destroy](destroy.md)                         | Implemented | [autonomous-agent](../use-cases/autonomous-agent.md) | Destroy a crannog after a confirmation          |
| [git-remote-crannog](git-remote-crannog.md)   | Implemented | [autonomous-agent](../use-cases/autonomous-agent.md) | git remote helper of the git causeway           |
| [install](install.md)                         | Implemented | [autonomous-agent](../use-cases/autonomous-agent.md) | `install.sh`: install or update crannog         |
| [list](list.md)                               | Implemented | [autonomous-agent](../use-cases/autonomous-agent.md) | List the repository's crannogs                  |
| [merge](merge.md)                             | Implemented | [autonomous-agent](../use-cases/autonomous-agent.md) | Fast-forward a branch to its running crannog    |
| [open](open.md)                               | Implemented | [host-tools](../use-cases/host-tools.md)            | Open a running crannog in the browser, Zed or a database client: `open <scheme>` |
| [paste](paste.md)                             | Implemented | [paste-into-session](../use-cases/paste-into-session.md) | Copy the files or the image on the clipboard into a running crannog; their paths on the clipboard |
| [preset list](preset-list.md)                 | Implemented | –                                                  | List bundled and user presets                   |
| [preset publish](preset-publish.md)           | Implemented | [autonomous-agent](../use-cases/autonomous-agent.md) | Write a preset to `.crannog/`                   |
| [push](push.md)                               | Implemented | [autonomous-agent](../use-cases/autonomous-agent.md) | `merge`, then push the branch like `git push`    |
| [refresh](refresh.md)                         | Implemented | [autonomous-agent](../use-cases/autonomous-agent.md) | Update a running crannog with the user's branches and tags |
| [secret](secret.md)                           | Implemented | [autonomous-agent](../use-cases/autonomous-agent.md) | Set, unset and list the proxy's secrets         |
| [Seatbelt](seatbelt.md)                       | Implemented | [autonomous-agent](../use-cases/autonomous-agent.md) | The binaries can write only where crannog must |
| [setup](setup.md)                             | Implemented | [autonomous-agent](../use-cases/autonomous-agent.md) | Format of `.crannog/` and what crannog expects  |
| [SSH causeway](ssh.md)                        | Implemented | [host-tools](../use-cases/host-tools.md)            | Reach a running crannog with SSH-based tools; `crannog ssh` (`--host`, `--path`, `--copy`) |
| [stop](stop.md)                               | Implemented | [autonomous-agent](../use-cases/autonomous-agent.md) | End the sessions of a crannog and stop it       |
| [url](url.md)                                 | Implemented | [host-tools](../use-cases/host-tools.md)            | Print the URL `open` opens, for scripts; `--copy` |

<!--
Feature file format:

# Feature name

- **Status:** Planned | In progress | Implemented | Deprecated
- **Use cases:** links to docs/use-cases/
- **Decisions:** links to docs/decisions/

## Summary
## Usage
## Behavior
-->
