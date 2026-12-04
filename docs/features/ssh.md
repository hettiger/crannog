# SSH causeway

- **Status:** Implemented
- **Use cases:** [Work in a crannog with tools on the host](../use-cases/host-tools.md)
- **Decisions:** [0032](../decisions/0032-ssh-causeway.md), [0027](../decisions/0027-cli-commands.md), [0014](../decisions/0014-host-stays-out-of-guest-writable-directories.md), [0019](../decisions/0019-sessions-and-auto-stop.md), [0021](../decisions/0021-crannog-state-on-the-host.md)

## Summary

Lets SSH-based tools on the host reach a running crannog by name: `ssh`,
`scp`, `sftp`, editors with remote development (e.g. Zed) and terminal
multiplexers. It runs over `container exec`, without a network port.
`crannog ssh` opens a shell in a crannog over it and prints its host and
path for other tools.

## Usage

Once, add this line at the top of `~/.ssh/config`, before any `Host` or
`Match` block:

```
Include ~/.crannog/ssh/config
```

Alternatively copy single Host blocks from
`~/.crannog/repositories/<id>/crannogs/<slug>/ssh/config` into
`~/.ssh/config`, before any `Host *`.

Then start the crannog and connect to the name `crannog ssh --host`
prints (`crannog list` shows it under `SSH HOST`):

```sh
crannog checkout -d
crannog ssh --host
ssh crannog-1a2b3c4d-main-3f2a1b0c
```

### crannog ssh

```sh
crannog ssh [branch] [-- command...]
```

Opens the agent's login shell in the repository in the crannog of
`branch` (default: the checked-out branch), or runs the command after `--`
there, with a terminal if crannog runs in one. `branch` completes to the
start branches of the repository's crannogs, running or not:

```sh
crannog ssh
crannog ssh feature/x -- npm test
```

For other tools and scripts, `--host` (`-H`) prints the crannog's SSH
host and `--path` (`-p`) the path of the repository in the crannog. Both
together, `-Hp` or `--hostpath`, print `<host>:<path>`, as scp, rsync and
sftp take it. `--copy` (`-c`) also copies what is printed to the
clipboard:

```sh
crannog ssh -H                          # crannog-1a2b3c4d-main-3f2a1b0c
crannog ssh -p                          # /work/Users/me/code/my-app
crannog ssh -cHp                        # crannog-1a2b3c4d-main-3f2a1b0c:/work/Users/me/code/my-app, copied
scp notes.txt "$(crannog ssh -Hp)/"
rsync -a "$(crannog ssh feature/x --hostpath)/build/" ./build/
```

### Zed

`crannog open zed` opens the repository in the crannog in Zed; see
[open](open.md), also for Zed's settings.

### JetBrains IDEs (PhpStorm)

Connect with JetBrains Gateway (or the Toolbox App): a new SSH connection
to the host from `crannog ssh --host`, user `agent`, then the IDE and the
project directory from `crannog ssh --path`.
Gateway reads the Host block through `ssh -G` and checks the host key in
the crannog's `known_hosts`. It installs the IDE in the crannog (in the
container's file system: a rebuild removes it) and downloads its client on
the Mac.

### Rex

Install Rex's server into the crannog from the Mac with
`rex server install ssh://<host>`, the host from `crannog ssh --host`. It copies the binary into the
container's file system (a rebuild removes it), then fails to set up a
service: a crannog has no systemd. Start the server over SSH instead,
passing it the crannog's environment (Rex gives its server only the
variables named with `--env`):

```sh
ssh crannog-1a2b3c4d-main-3f2a1b0c 'rex server start $(env | sed -n "s/^\([A-Za-z_][A-Za-z0-9_]*\)=.*/--env \1/p")'
```

The server runs until the crannog stops. Add the host in Rex with
`rex hosts add <host> ssh://<host>`.

## Behavior

- **Files on the host**, readable by the user only, written by the host
  only, never mounted into a crannog:

  ```
  ~/.crannog/ssh/                       0700
    config                              Include of all crannogs' Host blocks
    id_ed25519, id_ed25519.pub          client key of all crannogs
  ~/.crannog/repositories/<id>/crannogs/<slug>/ssh/   0700
    config                              the crannog's Host block
    known_hosts                         its host key, by the host name and
                                        as [<host>]:0 (JetBrains' client
                                        looks it up with port 0)
    ssh_host_ed25519_key                its private host key
  ```

  Every session start (`checkout`) writes them: keys once, the Host block
  and `known_hosts` every time, so the `ProxyCommand` names the paths of
  the crannog binary that ran and of the container CLI in its `PATH`
  (apps started from the Dock have a short `PATH`). `destroy` removes the
  crannog's directory and with it its files.
- **In the crannog**, every session start writes `/state/ssh/`
  (`ssh_host_ed25519_key`, `authorized_keys`) as the agent user, from
  content the host passes. If that fails, the session starts with a
  warning that SSH is not available.
- **A connection:** ssh runs the Host block's `ProxyCommand`,
  `crannog ssh-proxy --container-cli <path> <repository id> <branch slug>`.
  It checks the arguments and that the crannog runs; otherwise it fails with
  `the crannog of <branch> in <repository> is not running; start it with:
  crannog checkout -d <branch>`. It then replaces itself with
  `container exec` of a script that writes `/state/ssh/sshd_config` and
  runs `sshd -i` as the agent user. The config allows only the client
  key, sets the crannog's environment for sessions with `SetEnv` (except
  variables sshd sets itself and values with quotes, backslashes or
  control characters) and serves sftp internally. An image without sshd
  fails the connection with a message.
- **`crannog ssh`:**
  1. Fails if the branch has no crannog
     (`there is no crannog for <branch>`) or if it is not running, with
     the same message as `ssh-proxy`. It never starts a crannog.
  2. Fails if the crannog has no Host block yet:
     `SSH to the crannog of <branch> is not prepared; the next crannog
     checkout of it prepares it`.
  3. Runs `ssh -G <host>` and checks that the `ProxyCommand` ssh would
     use is crannog's `ssh-proxy` of this crannog (from any crannog
     binary, so copied Host blocks count). Otherwise it fails with
     `ssh does not use crannog's Host block for <host>. Add this line at
     the top of ~/.ssh/config, before any Host or Match block:` and the
     `Include` line.
  4. Replaces itself with
     `ssh -o ControlPath=none -t|-T <host> <command>`: `-t` if stdin and
     stdout are terminals, else `-T`. The agent's shell runs
     `cd <repository> && exec "$SHELL" -l`, with `-c` and the command after
     `--`, each argument quoted for the shell, like a session's. A
     control socket from your SSH configuration could not be created in
     Seatbelt, hence `ControlPath=none`. ssh's exit code is crannog's.
- **`crannog ssh --host`, `--path` and `--hostpath`** print to stdout and
  only fail if the branch has no crannog: it need not run, and the SSH
  configuration is not checked. They take no command after `--`.
  `--copy` puts the printed text, without the newline, on the clipboard
  with `/usr/bin/pbcopy`; without one of them it is an error.
- **Not a session:** connections do not count in `crannog list` and do
  not keep the crannog running. They end when the crannog stops: after
  its last session, with `crannog stop`, a rebuild or `destroy`.
- **Host blocks** set `HostKeyAlias`, `User agent`, the `ProxyCommand`,
  `IdentityFile`, `IdentitiesOnly yes`, `IdentityAgent none`,
  `ForwardAgent no`, `ForwardX11 no`, `PermitLocalCommand no`,
  `StrictHostKeyChecking yes`, `UpdateHostKeys no` and
  `UserKnownHostsFile`. Paths below `~/.crannog` are written with `~` and
  unquoted (zsh's completion of ssh hosts then follows the `Include`);
  ssh expands `~` to the home directory of the user database, which must
  match `$HOME`. In the `ProxyCommand` the paths of crannog and the
  container CLI are quoted for the shell and `%` is escaped; a path with a
  control character cannot be written and SSH is then not available.

## Caveats

- **Your `Host *` still applies** where a Host block sets nothing:
  `IdentityFile` (your key is offered to a crannog that rejects
  crannog's key), `RemoteForward` (opens ports of your Mac to the
  crannog), `SendEnv`, `RemoteCommand`. Keep such options away from
  crannogs, e.g. with `Match host !crannog-*` instead of `Host *`.
- **Mounts:** with the `Include`, your `ssh` runs what the Host blocks in
  `~/.crannog/repositories/` say. Never mount that directory, or parts of
  it, writable into a crannog.
- **PhpStorm** connects by the host name. When it asks "Add SSH key to
  agent?" for `~/.crannog/ssh/id_ed25519`, answer no: the key has no
  passphrase and is read from its file; in your agent it would be offered
  to other servers too.
- Tools that can only connect to a host and port, without
  `ProxyCommand`, cannot use the SSH causeway.
