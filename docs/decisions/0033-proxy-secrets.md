# 0033. Proxy secrets

- **Status:** Accepted
- **Date:** 2026-11-29

## Context

The proxy adds credentials to requests, so they never enter a crannog
([ADR 0009](0009-iron-proxy-proxy-causeway.md)). iron-proxy reads them from
files, the environment or external stores such as 1Password or Vault; it
cannot read the macOS keychain, as it runs in a Linux VM. Something must
put the user's tokens there: one token is often needed in every
repository, another in one repository only, and the setup that names them
is shared with the team in the repository. A token on the host's disk is
found by programs that scan for secrets and ends up in backups.

## Decision

- **Levels:** a secret is set globally, for a repository or for a crannog.
  A crannog uses the most specific one. `iron-proxy.yaml` names a secret
  only by its name, as `/run/secrets/<name>`, so where it comes
  from is each user's choice and never a change to the shared setup.
- **Commands only:** `crannog secret set`, `unset` and `list`
  ([secret](../features/secret.md)) maintain secrets; there are no files to
  edit. Values are read hidden from the terminal or from a pipe, never
  from arguments, and never shown.
- **On the host, a keychain of crannog's own:**
  `~/.crannog/secrets/crannog-secrets.keychain-db`, outside the user's
  search list, so the user's keychains stay as they are. It has a
  directory of its own, as `security` keeps a hidden lock file next to it;
  Keychain Access names it after the file, `crannog-secrets`. One generic password per secret:
  service `crannog global`, `crannog repository <id>` or
  `crannog crannog <id>/<slug>`, account the name, a label that names the
  repository and branch. crannog creates it on the first `secret set`.
- **Its password in the login keychain:** a random password, kept as the
  one item "crannog keychain" in the login keychain. crannog unlocks its
  keychain with it, so the user is never asked for a password. Seatbelt
  leaves the login keychain read-only for crannog
  ([ADR 0030](0030-seatbelt.md)): `install.sh` adds the item
  ([ADR 0006](0006-repository-layout.md)). The keychain never locks
  itself; it is locked after a restart, and crannog unlocks it again.
- **Through `/usr/bin/security`:** no cgo. Passwords and values go on the
  standard input of `security -i`, never into a process's arguments.
  crannog's own signature does not matter, so an update of crannog asks
  nothing.
- **In the proxy, a tmpfs:** the proxy has a tmpfs at `/run/secrets`,
  where Docker and Compose put secrets too. crannog writes the secrets
  that apply to the crannog there through `container exec` on stdin,
  removes the others and reloads the proxy, whenever what applies to a
  running proxy changes ([secret](../features/secret.md#the-proxy)).
  Plaintext exists only in the proxy's memory.
- **Variables for set secrets, `secret_env`:** a setup can name
  environment variables per secret, set in a crannog only while the secret
  applies to it on any level ([setup](../features/setup.md#configyml)).
  An agent that sends no request without a credential, such as Claude
  Code, needs its placeholder exactly when the secret is set: with it, the
  proxy logs it in; without it, its own login works. They belong in the
  setup, next to the rule in `iron-proxy.yaml` that swaps the placeholder.
  They are part of the container's environment, like `env`: a change of
  which of them apply takes effect with a rebuild by `apply` or a checkout
  without running sessions ([ADR 0022](0022-rebuilds.md)). `secret set`
  and `unset` rebuild nothing and end no session; they always say that
  such variables take effect with `crannog apply`.
- **Claude Code's subscription token in the default preset:** the
  default preset sets its placeholder `CLAUDE_CODE_OAUTH_TOKEN` and the
  rule for the secret `claude-subscription-token`
  ([default preset](../features/default-preset.md)). The placeholder takes
  precedence over a login with `/login`: who prefers that uses a preset or
  setup of their own without it.
- **Lifecycle:** `destroy` deletes the crannog's own level. A repository's
  secrets can be removed with it by the id in the service.

The [spike](../spikes/proxy-secrets/README.md) confirmed the tmpfs and the
keychain in Seatbelt without a dialog.

## Alternatives

- **One path per level in `iron-proxy.yaml`, three mounts:** no copies,
  but the shared setup would decide the level, and a colleague who wants a
  more specific secret would change it for everyone.
- **Files in `~/.crannog`, mode 0600, copied into a host directory the
  proxy mounts:** simple, but plaintext on the host's disk and in backups.
- **Encrypting those files with a key in the keychain:** the proxy still
  needs plaintext copies next to them.
- **SQLite:** cgo or a large dependency; one item per secret is atomic on
  its own.
- **The login keychain for the secrets themselves:** clutters the user's
  keychain; removing crannog would leave items behind.
- **A password of the user's own for crannog's keychain:** a prompt after
  every restart. It can be added later as an option.
- **The tmpfs at `/etc/iron-proxy/secrets`, next to the configuration:**
  the read-only mount of the proxy's directory needs an empty mount point
  for it on the host. `/secrets` is shorter but follows no convention.
- **A named volume per proxy:** a disk image on the host with the value in
  plaintext.
- **iron-proxy's `env` source:** fixed at the proxy's start; a new token
  needs a restart.
- **1Password, Vault or AWS as the source:** possible in `iron-proxy.yaml`
  as it is, but needs an access token in the proxy, itself a secret, and
  an account.
- **The subscription token as a commented example in the default
  preset:** a user who relies on the secret cannot start Claude Code in a
  repository without `.crannog/`, short of a preset of their own.
- **Setting the placeholder only when the secret applies to the
  crannog:** both kinds of login would work, but setting or unsetting the
  secret would change the crannog's environment and need a restart.
- **iron-proxy's `inject` instead of `replace`, without a placeholder:**
  iron-proxy skips an `inject` whose file is missing, but Claude Code
  sends no request without a credential, so the secret alone would no
  longer log it in.
- **`secret_env` in the global configuration:** a variable without the
  repository's rule in `iron-proxy.yaml` would send the placeholder
  upstream and keep the agent's own login from working.
- **Setting the variables per session (`container exec --env`):** SSH
  sessions get the container's environment; more complexity than a
  rebuild is worth.
- **`secret set` rebuilding running crannogs or ending sessions:** a
  surprising side effect of storing a token.
- **Listing the crannogs whose environment a `secret set` changes:** it
  would read every crannog's setup.
- **Checking that `iron-proxy.yaml` uses a secret:** crannog would have to
  understand iron-proxy's rule format.
- **Reading values with `security -w`:** it prints a value that is not
  printable as bare hex, which cannot be told from a value that is hex.
- **Values over 1.5 KiB**, split across several items or encrypted in a
  file with a key in the keychain: the proxy puts a secret into HTTP
  requests, where tokens are short. A private key or a JSON credential is
  used by a program to sign, so it would be needed in the crannog, not in
  the proxy.

## Consequences

- A secret is set once for all crannogs, or more specifically where
  needed, without touching the shared setup.
- Programs that scan the disk for secrets and backups find none: the
  keychain is encrypted, the proxy keeps them in memory.
- A process of the same user that targets crannog can still read them:
  through `security` or `container exec` into the proxy.
- Installing with `go install` alone leaves out the login item:
  `secret set` then fails and points to `install.sh`. Without crannog's
  keychain, nothing about secrets runs.
- With the default preset, Claude Code needs the secret
  `claude-subscription-token`; without it, its requests fail as
  unauthorized and `/login` does not help.
- Crannogs created before the tmpfs cannot get secrets: they are
  destroyed and checked out again. Nothing is migrated before the first
  release.
- Starting a proxy with secrets takes an `exec` per secret and a reload.
- A value is at most 1.5 KiB: it goes as hex on one command line of
  `security -i`, which reads at most 4 KiB and would run the rest as
  further commands. Tokens fit.
