# open

- **Status:** Implemented
- **Use cases:** [Work in a crannog with tools on the host](../use-cases/host-tools.md)
- **Decisions:** [0027](../decisions/0027-cli-commands.md), [0029](../decisions/0029-managed-instructions-block.md), [0030](../decisions/0030-seatbelt.md), [0031](../decisions/0031-process-starts.md), [0032](../decisions/0032-ssh-causeway.md)

## Summary

Opens a URL of the running crannog of a branch in its app on the Mac. The
scheme of the URL is the subcommand: `https` and `http` open a server in
the crannog in the browser, at the crannog's address, `zed` the
repository in it in Zed, as a remote project over the
[SSH causeway](ssh.md), `mysql` and `postgres` its database server in a
database client. [url](url.md) prints the same URL instead.

## Usage

```sh
crannog open https    [branch] [-p <port>]
crannog open http     [branch] [-p <port>]
crannog open zed      [branch]
crannog open mysql    [branch] [-p <port>]
crannog open postgres [branch] [-p <port>]
```

The scheme comes first and is required: `crannog open` without one shows
its help with the list of schemes. `branch` defaults to the checked-out
branch, for every scheme. Both complete in the shell: the schemes, then
the start branches of the repository's crannogs, running or not:

```sh
crannog checkout -d
crannog open https                    # https://<address>
crannog open http -p 8080             # http://<address>:8080
crannog open zed feature/x
crannog open mysql                    # mysql://root@<address>:3306
crannog open postgres -p 5433         # postgres://postgres@<address>:5433
```

crannog says what it opened:

```
✓ Opened http://192.168.64.5:8080 in your browser
```

Which server answers in the crannog is up to its setup. `-p` is short for
`--port`, which `zed` does not have. `zed` needs the `Include` of the SSH
causeway in `~/.ssh/config`. Close the browser tab or the project in Zed;
there is no command for it.

Each scheme is named after the scheme of the URL crannog opens; new
schemes follow this convention.

### Databases

`mysql` and `postgres` rely on a convention that the
[managed instructions block](../glossary.md#managed-instructions-block)
teaches the agents, for every database server they add to the setup and
whenever they check or restart one: the server runs on its default port (3306,
5432), listening on all addresses, and lets the superuser connect from any
address without a password, MySQL's `root` as `root@'%'`, PostgreSQL's
`postgres` (`trust` in `pg_hba.conf`). Only the Mac reaches the crannog's
address. The URL names no database. macOS hands it to the app registered
for `mysql://` or `postgres://`, e.g. TablePlus; for other clients, copy
the URL with `crannog url mysql -c`. Servers with other users or
passwords are connected by hand, with the address from the URL.

### Zed's settings

Zed takes the settings of a remote project from the entry of its host in
`ssh_connections`, if there is one:

```json
{
  "ssh_connections": [
    {
      "host": "crannog-1a2b3c4d-main-3f2a1b0c",
      "nickname": "my-app main",
      "upload_binary_over_ssh": true,
      "projects": [{ "paths": ["/work/Users/me/code/my-app"] }]
    }
  ]
}
```

`host` is what `crannog ssh --host` prints, the path what
`crannog ssh --path` prints. With `projects` the crannog is in Zed's
list of remote projects too.

`upload_binary_over_ssh` makes Zed download its server on the Mac and
upload it, so `zed.dev` need not be on the proxy's allowlist. Zed opens a
remote project in Restricted Mode; once trusted, it may download language
servers and ACP agents in the crannog. The [default
preset](default-preset.md) allows the ACP agent registry, GitHub's release
downloads and SchemaStore. If the allowlist blocks something, set
`warn: true` in `.crannog/iron-proxy.yaml` for a while, apply it with
`crannog apply` and add what the proxy's log shows.

## Behavior

- **`https`, `http`:**
  1. Fails if the branch has no crannog (`there is no crannog for
     <branch>`) or if it is not running, with the message of
     [`crannog ssh`](ssh.md). It never starts a crannog.
  2. Takes the crannog's address on its internal network. The Mac
     reaches it; the address can change from start to start.
  3. Checks that something accepts a TCP connection on the address and
     port (443 for `https`, 80 for `http`, or `--port`) within 2 seconds,
     without sending anything. Otherwise it fails with `nothing answers on
     <url>` and opens nothing.
  4. Runs `/usr/bin/open` with the URL, `<scheme>://<address>`, with
     `:<port>` only if `--port` is given, and prints `✓ Opened <url> in
     your browser` to stderr.
- **`mysql`, `postgres`:** like `https`, with the database's default port
  unless `--port` is given. The URL is
  `mysql://root@<address>:<port>` or
  `postgres://postgres@<address>:<port>`, always with the port; crannog
  prints `✓ Opened <url> in your database client`.
- **`zed`:**
  1. The same checks as `crannog ssh`, with the same messages: the
     crannog exists and runs, its Host block exists, and `ssh -G` shows
     crannog's `ProxyCommand` for its host.
  2. Runs `/usr/bin/open` with `zed://ssh/<host><path>`, with the path
     of the repository in the crannog escaped for the URL (Zed decodes
     it), and prints `✓ Opened <url> in Zed`.
     macOS hands the URL to Zed, starting it if needed; Zed connects with
     the system `ssh` and your SSH configuration. Zed's own command line
     tool `zed` cannot be used: it starts Zed in a way that fails in any
     sandbox, Seatbelt too.
- If `open` fails, e.g. without Zed or a database client, the error names
  the URL and `open`'s message.
- An unknown scheme (`unknown scheme "<word>" for "crannog open"; the
  schemes are https, http, zed, mysql, postgres`), more than one branch,
  `--port` for `zed` and a port outside 1–65535 are errors before
  anything runs.
