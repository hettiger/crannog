# default preset

- **Status:** Implemented
- **Use cases:** [Let a coding agent work autonomously](../use-cases/autonomous-agent.md)
- **Decisions:** [0009](../decisions/0009-iron-proxy-proxy-causeway.md), [0011](../decisions/0011-agent-home.md), [0012](../decisions/0012-shared-package-caches.md), [0020](../decisions/0020-readiness-marker.md), [0026](../decisions/0026-presets.md), [0028](../decisions/0028-agents-in-the-default-image.md), [0029](../decisions/0029-managed-instructions-block.md), [0033](../decisions/0033-proxy-secrets.md), [0035](../decisions/0035-shared-directory.md)

## Summary

The bundled preset crannog uses for repositories without `.crannog/`
(`internal/preset/bundled/default/`).

## Usage

Used automatically. `crannog preset publish default` writes it to
`.crannog/`; a user preset `~/.crannog/presets/default/` replaces it.

## Behavior

- **`config.yml`:** session `claude --dangerously-skip-permissions`, 4
  CPUs, 4G, iron-proxy 0.61.0 pinned by digest; proxy variables via
  `CRANNOG_PROXY_URL`, `NODE_USE_ENV_PROXY`, the CA for Node and Codex,
  the agent homes of Claude Code, Codex, OpenCode and Pi, Codex's and
  OpenCode's state in `/state`, npm and Playwright caches; mounts
  of the CA, the agent homes, the caches and the repository's
  [shared directory](setup.md#shared-directory) at `/shared`. It reads
  nothing from the host's environment. `secret_env` sets the placeholders
  `CLAUDE_CODE_OAUTH_TOKEN` for the secret `claude-subscription-token`
  and `OPENAI_API_KEY` for `openai-api-key`, only in crannogs the secret
  applies to.
- **`iron-proxy.yaml`:** tunnel listener `:8080`, TLS interception with the
  crannog's CA, metrics and management API on loopback, deny by default.
  Allowlist: `*.anthropic.com`, `*.claude.ai`, `*.claude.com`,
  `*.openai.com`, `*.chatgpt.com`, `opencode.ai`, `models.opencode.ai`,
  `pi.dev`, `registry.npmjs.org`, `deb.debian.org` (also serves Debian's
  security updates), `cdn.agentclientprotocol.com` (Zed's ACP agent
  registry), `github.com` and `release-assets.githubusercontent.com`
  (release downloads, e.g. of ACP agents), `www.schemastore.org` (schemas
  for JSON and YAML language servers). The [secret](secret.md) rules, with
  `require_tls: true`, for Claude Code's subscription token
  (`api.anthropic.com`, `mcp-proxy.anthropic.com`) and an OpenAI API key
  (`api.openai.com`). With the secret `claude-subscription-token`,
  Claude Code needs no login
  ([example](secret.md#example-claude-codes-subscription-token));
  without it, `/login` works. Setting or unsetting a secret takes effect
  with [apply](apply.md) or a checkout without running sessions.
- **`container/`:** Debian trixie with the four agents, Node.js 24 and
  OpenSSH's server for the [SSH causeway](ssh.md) (no service runs).
  `/etc/sudoers.d/proxy` keeps the proxy variables for `sudo`; apt sources
  stay `http://`. The entrypoint trusts the CA, owns the volumes, creates
  `/state/codex` and `/state/opencode` (they must match `CODEX_SQLITE_HOME`
  and `OPENCODE_DB` in `config.yml`), writes the readiness marker and idles
  with a TERM trap, so `container stop` does not wait for its timeout.
