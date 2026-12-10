# paste

- **Status:** Implemented
- **Use cases:** [Give the agent images and files from the Mac](../use-cases/paste-into-session.md)
- **Decisions:** [0037](../decisions/0037-paste-causeway.md), [0038](../decisions/0038-crannog-macos.md), [0027](../decisions/0027-cli-commands.md), [0031](../decisions/0031-process-starts.md)

## Summary

The paste causeway: copies the files or the image on the Mac's clipboard
into a running crannog and puts their paths in the crannog on the
clipboard, to paste into the agent with Cmd+V.

## Usage

```sh
crannog paste [branch]
```

`branch` defaults to the checked-out branch; the crannog must exist and
run. `branch` completes to the start branches of the repository's
crannogs, running or not.

A screenshot, step by step:

1. Copy a screenshot to the clipboard (Cmd+Ctrl+Shift+4).
2. `crannog paste` prints
   `/tmp/crannog-paste/019b0a6e-5c1f-7d3a-9e42-6b8f2c1d4e57/clipboard.png` and puts it on
   the clipboard.
3. Cmd+V in the agent's session pastes the path; the agent attaches the
   image.

Files and folders copied in the Finder (Cmd+C) work the same way, all of
them at once.

## Behavior

1. Fails if there is no crannog for the branch.
2. Reads the clipboard with `crannog-macos pasteboard read`
   ([ADR 0038](../decisions/0038-crannog-macos.md)):
   - files and folders copied in the Finder, if there are any: their
     paths on the Mac;
   - otherwise an image: PNG as it is, other formats (TIFF, e.g. from a
     browser or Preview) converted to PNG;
   - otherwise it fails, the clipboard unchanged.

   Two items with the same name, `/` or a name with a control character
   are an error.
3. Self-repair runs first, so a crannog without a session is stopped
   ([ADR 0019](../decisions/0019-sessions-and-auto-stop.md)). Takes the
   crannog's lock, waiting for other crannog commands. A crannog that
   does not run is an error; `paste` never starts it.
4. Packs the items with the Mac's `tar` (`/usr/bin/tar`, in GNU format,
   without macOS metadata: no `._*` files, extended attributes, ACLs or
   file flags) into an archive in a temporary directory of crannog's,
   deleted afterwards. Folders are packed with everything in them;
   symlinks stay symlinks. An image is written there first, as
   `clipboard.png`.
5. Unpacks them in the crannog as the agent user, through
   `container exec`, into a new directory `/tmp/crannog-paste/<uuid>`,
   named with a new UUID of version 7, which sorts by time. A crannog's
   image without `tar` fails with a message. Without a timeout: large
   folders take their time.
6. Prints the paths of the items in the crannog to stdout and puts them
   on the clipboard with `pbcopy`: separated by spaces, every character
   outside letters, digits and `-_./=:@%+,` escaped with `\`, as a
   terminal inserts dropped files. Characters outside ASCII stay as they
   are. On stderr: `✓ Pasted 3 items into the crannog of main` (or `the
   image`), then that the paths are on the clipboard.

The items stay in the crannog until it stops. A failure leaves the
clipboard unchanged. Packing comes first, so a failure there leaves the
crannog untouched; a failure while unpacking leaves what arrived in the
paste's directory.

## Requirements

- `crannog-macos` next to `crannog`, which `install.sh` installs; it
  needs the Xcode Command Line Tools ([install](install.md)). Without
  it, `paste` fails and says so.
- `tar` in the crannog's image ([setup](setup.md)).
- Reading files in protected folders (Desktop, Documents, Downloads)
  needs the terminal's permission in the macOS privacy settings, as for
  any command run in it.
