# 0037. Paste causeway

- **Status:** Accepted
- **Date:** 2026-12-09

## Context

Users show agents screenshots, images and files from their Mac. An agent
in a crannog cannot read the Mac's clipboard: Ctrl+V in Claude Code and
the other agents reads the clipboard of the system they run on, the
crannog's Linux, which has none. A file dragged into the terminal inserts
its path on the Mac, which does not exist in the crannog. Terminals pass
only text, not images.

crannog's host code never writes into directories a guest can write to
([ADR 0014](0014-host-stays-out-of-guest-writable-directories.md)), and
it reads and writes on the host only below its anchors
([ADR 0013](0013-host-file-access.md)).

## Decision

- **A causeway the user uses by command:** `crannog paste [branch]`
  copies what is on the Mac's clipboard into the running crannog of
  `branch`, by default the checked-out one. It never starts a crannog.
  One way only: nothing passes from the crannog to the host.
- **What it copies:** the files and folders copied in the Finder, if
  the clipboard has any; otherwise an image, as `clipboard.png`. The
  Finder puts a file's icon on the clipboard next to the file, so files
  come first. Text alone is an error.
- **How:** the Mac's `tar` packs what the user chose and the crannog
  unpacks it, through `container exec` as the agent user. crannog itself
  never opens the files. The archive, and an image before it is packed,
  go through a temporary directory of crannog's, so the crannog is
  touched only once everything is packed. Symlinks stay symlinks, and no
  macOS metadata (`._*` files, extended attributes) is packed.
- **Where:** each paste gets a directory of its own,
  `/tmp/crannog-paste/<uuid>`, named by the host with a new UUID of
  version 7, the items in it under their own names. The name is new for
  every paste and sorts by time, as the session files do
  ([ADR 0019](0019-sessions-and-auto-stop.md)). The directory is gone
  when the crannog stops; there is nothing to clean up.
- **Back to the user:** crannog replaces the clipboard with the paths of
  the items in the crannog and prints them, separated by spaces and with
  special characters escaped by `\`, as a terminal inserts dropped
  files. The user pastes them into the agent with Cmd+V; agents attach
  an image whose path they get.
- **No limit:** the user chooses what to paste; crannog does not ask
  before large folders.
- The clipboard is read by `crannog-macos`
  ([ADR 0038](0038-crannog-macos.md)).

## Alternatives

- **Ctrl+V in the agent, fed by the host:** replacements for `xclip` and
  `wl-paste` in the crannog serve images that `crannog checkout` either
  pushes whenever the Mac's clipboard changes, so every image copied
  during a session reaches the crannog, or fetches on request over a
  pipe from the crannog, a channel from crannog to host through which
  the agent could read the clipboard at any time. Both work only for
  agents that read the clipboard through such programs.
- **Writing into a mounted directory, e.g. the shared directory:** host
  code would write where a guest can write
  ([ADR 0014](0014-host-stays-out-of-guest-writable-directories.md)).
- **crannog reading the files and packing them in Go:** crannog would
  open any host path the clipboard names, outside its anchors
  ([ADR 0013](0013-host-file-access.md)).
- **A persistent location, e.g. in `/state`:** pastes would pile up and
  need cleaning up; the agent reads a pasted file right away.
- **A confirmation before large pastes:** the user chose the files.
- **A timestamp as the directory's name:** two pastes in the same second
  need a suffix, which the crannog has to find by trying names.

## Consequences

- `crannog paste` reads any file the user copied, with the user's rights.
  A file copied by mistake reaches the agent; the clipboard shows what
  was pasted.
- The crannog's image needs `tar`, for `paste` only. The default image has
  it; without it, `paste` fails and says so.
- An agent gets nothing it did not get before: the user decides each
  paste, and the paste causeway cannot be used from inside the crannog.
- A pasted image or folder uses the crannog's `/tmp` until the crannog
  stops.
