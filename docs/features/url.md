# url

- **Status:** Implemented
- **Use cases:** [Work in a crannog with tools on the host](../use-cases/host-tools.md)
- **Decisions:** [0027](../decisions/0027-cli-commands.md), [0031](../decisions/0031-process-starts.md)

## Summary

Prints the URL that [open](open.md) opens for the crannog of a branch, for
pipes, subshells and tools that are not the app macOS hands the URL to;
`--copy` also copies it to the clipboard.

## Usage

```sh
crannog url <scheme> [branch] [-p <port>] [-c]
```

The schemes are those of `open`: `https`, `http`, `zed`, `mysql`,
`postgres`. The scheme is required: `crannog url` without one shows its
help with the list of schemes. `branch` defaults to the checked-out branch.
Both complete in the shell like `open`'s. `-p` (`--port`) exists for every
scheme but `zed`; `-c` (`--copy`) for all.

```sh
curl -s "$(crannog url https)/health"
crannog url http -p 8080              # http://<address>:8080
crannog url postgres -c               # prints and copies postgres://postgres@<address>:5432
crannog url zed feature/x             # zed://ssh/<host><path>
```

## Behavior

- Prints the raw URL and a newline to stdout, nothing else; the URL is the
  one `open` would open, built the same way (see [open](open.md)).
- Checks only what the URL is built from:
  - `https`, `http`, `mysql`, `postgres`: the crannog must exist and run,
    for its address, with the messages of `open`. Nothing has to answer
    on the port.
  - `zed`: the crannog must exist, running or not. The SSH configuration
    is not checked.
- Never starts a crannog and opens nothing.
- **`--copy`** also puts the URL, without the newline, on the clipboard
  with `/usr/bin/pbcopy`, after printing it.
- An unknown scheme, more than one branch, `--port` for `zed` and a port
  outside 1–65535 are errors before anything runs, as for `open`.
