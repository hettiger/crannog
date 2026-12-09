# 0038. crannog-macos

- **Status:** Accepted
- **Date:** 2026-12-09

## Context

The paste causeway ([ADR 0037](0037-paste-causeway.md)) reads files and
images from the Mac's clipboard. `pbpaste` gives only text; files and
images need AppKit's pasteboard. Go reaches AppKit only through cgo,
which needs a C compiler and cannot cross-compile: today `make build`
builds the Mac binaries on Linux too, e.g. in a crannog. crannog is
installed with `go install` on the user's Mac
([ADR 0006](0006-repository-layout.md)).

## Decision

- **A binary of its own, `crannog-macos`:** crannog's way into the
  frameworks of macOS, with cgo. crannog runs it like any program on the
  host, from one place, `internal/macos/macos.go`, with one function per
  operation ([ADR 0031](0031-process-starts.md)).
- **Generic, but nothing in advance:** one subcommand per task, today only
  `crannog-macos pasteboard read`. A later task that needs a framework of
  macOS becomes a subcommand, not another binary.
- **It reads, crannog decides:** `crannog-macos` only prints what it
  read: the paths of the files on the clipboard, else an image as PNG
  (AppKit converts TIFF and other formats), else nothing. It writes no
  files; what follows is crannog's.
- **Installed next to crannog:** `go install` puts it next to `crannog`,
  where crannog looks for it, with crannog's symlink resolved. It is not
  linked into `/usr/local/bin`: nobody runs it by hand.
- **Seatbelt** confines it like the other binaries
  ([ADR 0030](0030-seatbelt.md)).
- **Not in it:** writing the clipboard stays with `pbcopy`, so `crannog
  ssh --copy` and `crannog url --copy` need no C compiler; and nothing
  that runs as root, which belongs in a helper of its own that does as
  little as possible.

## Alternatives

- **`osascript` with JavaScript (JXA):** nothing to build, but the logic
  is a script embedded in Go, testable only on a Mac, and Apple no longer
  develops JXA.
- **AppleScript's `the clipboard as`:** gives only the first of several
  files.
- **purego, AppKit without cgo:** builds on Linux, but adds a dependency
  and hooks into Go's runtime, only to spare the Command Line Tools,
  which crannog's users have anyway.
- **A Swift program:** a second toolchain and language for one task.
- **cgo in crannog itself:** every build of crannog would need a C
  compiler, and `make build` on Linux would fail.
- **A binary per task (`crannog-pasteboard`):** each further task adds a
  binary to install, and renaming one later leaves the old one behind.

## Consequences

- Installing crannog needs the Xcode Command Line Tools, which Apple's
  `git` and Homebrew need too. `install.sh` checks for them first and
  builds with cgo explicitly.
- Without `crannog-macos`, only `crannog paste` fails, and says how to
  install it.
- On Linux, `crannog-macos` builds without its AppKit part, which fails,
  so `make check` works in a crannog; `make build` there builds the other
  binaries only. The AppKit part is tested by hand on a Mac.
