# secret

- **Status:** Implemented
- **Use cases:** [Let a coding agent work autonomously](../use-cases/autonomous-agent.md)
- **Decisions:** [0009](../decisions/0009-iron-proxy-proxy-causeway.md), [0027](../decisions/0027-cli-commands.md), [0030](../decisions/0030-seatbelt.md), [0031](../decisions/0031-process-starts.md), [0033](../decisions/0033-proxy-secrets.md)

## Summary

Sets, unsets and lists the secrets the proxy adds to requests: globally,
for a repository or for a crannog. A crannog uses the most specific one.

## Usage

```sh
crannog secret set <name> [-g | -r | -c [branch]]
crannog secret unset <name> [-a [branch] | -g | -r | -c [branch]]
crannog secret list [-c [branch]]
crannog secret list <name>
```

`-g` (`--global`) is the global level, `-r` (`--repository`) the current
repository, `-c` (`--crannog`) the crannog of `branch`, by default the
checked-out one. `set` defaults to `-g`, `unset` to `-a` (`--all`), also
with a branch: globally, the current repository and the crannog of
`branch`. `-g` works outside a repository. Names complete, and after `-c` or `-a` branches;
completing names unlocks crannog's keychain.

A name has letters, digits, `.`, `_` and `-`, starts with a letter or
digit and has at most 128 characters. `iron-proxy.yaml` uses it as
`/run/secrets/<name>` ([setup](setup.md#iron-proxyyaml)):

```yaml
- name: secrets
  config:
    secrets:
      - source: { type: file, path: /run/secrets/claude-subscription-token }
        replace:
          proxy_value: sk-ant-oat01-proxy-claude-subscription-token
          match_headers: [Authorization]
        rules:
          - host: api.anthropic.com
            require_tls: true
```

### Example: Claude Code's subscription token

The token never enters the crannog: the crannog has only a placeholder,
the proxy swaps it for the secret. The [default preset](default-preset.md)
works this way, so with it, steps 1 and 2 are all there is to do; steps 3
and 4 are for a setup of your own. Without the secret, Claude Code logs in
with `/login` instead.

1. Create the token with `claude setup-token`. It needs no host
   installation: run it in a crannog, e.g. with
   `crannog checkout -- zsh`, which opens a shell instead of the session
   command. It prints the token once; copy it.
2. Set it on the host: `crannog secret set claude-subscription-token`
   (hidden input, or a pipe). The crannog gets the placeholder with
   [apply](apply.md), or with the next checkout without running sessions;
   both rebuild it. `crannog secret unset` takes it away the same way.
3. Name the placeholder in `config.yml` under `secret_env`, so that the
   crannog has it only while the secret applies to it
   ([setup](setup.md#configyml)):

   ```yaml
   secret_env:
     claude-subscription-token:
       CLAUDE_CODE_OAUTH_TOKEN: sk-ant-oat01-proxy-claude-subscription-token
   ```

   It must start like a real token (`sk-ant-oat01-`), as Claude Code
   checks the prefix in places. It takes precedence over a login in the
   agent home.
4. Add the rule above to `iron-proxy.yaml`, for `api.anthropic.com` and
   `mcp-proxy.anthropic.com` (claude.ai's connectors), and
   [apply](apply.md) the changes.

The default preset does the same for an OpenAI API key: the secret
`openai-api-key`, the placeholder `OPENAI_API_KEY` and a rule for
`api.openai.com`.

## Behavior

### set

1. Checks the name and the level; `-c` needs an existing crannog. `-r` and
   `-c` record the repository's path, to name it later.
2. Creates crannog's keychain
   `~/.crannog/secrets/crannog-secrets.keychain-db` (the directory
   readable by the user only) on the first use and says so, or unlocks
   it, with the password from the item "crannog keychain" in the login
   keychain. Without that item: an error that points to `install.sh`.
3. Reads the value: hidden, from the terminal; from a pipe, all of stdin
   without one trailing newline (`\n` or `\r\n`). Empty or larger than
   1.5 KiB (1536 bytes) is an error: the value goes as hex on one command
   line of `security -i`, which reads at most 4 KiB.
4. Stores it and prints `<name> is set globally`, `… for <repository>`
   or `… for the crannog of <branch>`, then where more specific levels
   override it:

   ```
   ✓ github-token is set globally
   ! Overridden in
       ~/code/acme/shop (repository)
       ~/code/acme/api, feature/x (crannog)
   ```

5. Says, always, when environment variables a setup sets for the secret
   (`secret_env`, [setup](setup.md#configyml)) take effect; `set`
   rebuilds nothing and ends no session:

   ```
   ✓ claude-subscription-token is set globally
   Environment variables a setup sets for claude-subscription-token take effect with crannog apply
   ```

6. Updates the running proxies, in all repositories, whose crannog uses
   this level for the name and lists them. A proxy that cannot be updated is an error after the
   others; the secret stays set, `crannog apply` repairs it.

### unset

Deletes the name from the levels given, and says from which:
`✓ github-token is unset for ~/code/acme/shop`. If a less specific
level takes over, it says so: `The crannogs of ~/code/acme/shop now use
the global github-token`. Like `set`, it says once that environment
variables a setup sets for the secret take effect with `crannog apply`,
then updates the running proxies. A
name set on none of the levels is an error. A level that cannot be
deleted is an error after the others are unset and their proxies
updated. Outside a repository, a branch is an error. Other repositories and
crannogs keep theirs. Unlike `set`, `-c` needs no existing crannog, so the
secrets of a destroyed one can still be removed, e.g. after `destroy`
could not delete them.

### list

Without a name: one row per secret that applies to the crannog of the
checked-out branch (or of `-c branch`, which must exist), or, without one, to the
repository; outside a repository, the global ones. Never values.

```
NAME          USED        ALSO SET
github-token  crannog     repository, global
npm-token     global
stripe-key    repository
```

Names kept for repositories or crannogs that no longer exist are listed
after it. With a name: where it is set, in all repositories and crannogs,
marked `(not found)` for a repository whose recorded path is gone or a
crannog whose host directory is.

### The proxy

The proxy has a tmpfs at `/run/secrets`. crannog fills it
through `container exec`: each secret on stdin, as a file readable by the
proxy's user only, then removes the files of other names and reloads the
proxy. It does so when the proxy starts (before the crannog), when `set`
or `unset` change what a running proxy uses, and on
[apply](apply.md) if the proxy runs. It writes only into a tmpfs: a proxy
without one, from a crannog created before secrets, is an error once a
secret applies to it; such a crannog is destroyed and checked out again.
Without crannog's keychain, nothing runs.

[destroy](destroy.md) deletes the crannog's own secrets.

### The keychain

`~/.crannog/secrets/crannog-secrets.keychain-db` is not in the user's
search list and never locks itself. Neither the file nor its directory may be a
symlink. Each secret is a generic password with the service
`crannog global`, `crannog repository <id>` or
`crannog crannog <id>/<slug>`, the name as account, and a label such as
`github-token (~/code/acme/shop, feature/x)`, at most 256 bytes, with `?`
for control characters. crannog runs
`/usr/bin/security` for it, with passwords and values on the stdin of
`security -i`, never as arguments. Removing `~/.crannog` removes the
keychain; the item "crannog keychain" in the login keychain stays.
