# 0006. Repository layout

- **Status:** Accepted
- **Date:** 2026-11-01

## Context

crannog ships three binaries: `crannog`, the git remote helper
`git-remote-crannog` ([ADR 0015](0015-git-causeway.md)), which git finds by
its name in `PATH`, and `crannog-macos`
([ADR 0038](0038-crannog-macos.md)), which crannog runs for what needs a
framework of macOS. More products, e.g. a macOS menu bar app, may follow.
The number of Cobra commands grows, and the end-to-end test needs Apple
Containers, which unit tests do not.

## Decision

- **One directory per binary** at the top level of one Go module; the
  module's root holds no Go package:

  ```
  go.mod                # module github.com/hettiger/crannog
  crannog/main.go       # package main: calls cmd.Execute()
  crannog/cmd/          # package cmd: Cobra commands, one file per command
  git-remote-crannog/   # package main: the git remote helper
  crannog-macos/        # package main: macOS frameworks through cgo
  internal/             # packages shared by the binaries
  e2e/                  # end-to-end smoke test
  ```

- **Commands** are registered in `init()` of their file in `crannog/cmd/`;
  a subcommand's file is `<parent>_<subcommand>.go`, e.g. `open_zed.go`.
- **Version:** injected into `crannog/cmd` at build time with `-ldflags`,
  defaulting to `dev`. The helper has no version.
- **Installing:** `install.sh` in the module's root, run with
  `curl ... | bash`: `go install github.com/hettiger/crannog/...@latest`
  installs the binaries, with cgo; symlinks in `/usr/local/bin` make
  `crannog` and `git-remote-crannog` visible to git clients without the
  shell's `PATH`, it installs the man page in
  `/usr/local/share/man/man1`, and it does what crannog
  cannot do in Seatbelt ([ADR 0030](0030-seatbelt.md)), such as adding an
  item to the login keychain. Go is required, `GOPATH/bin` in `PATH` is
  not. `make install` runs it with `--local`, which installs the checkout
  with `go install ./...` instead. `make build` builds the binaries into
  `dist/` for macOS on Apple Silicon
  ([ADR 0008](0008-apple-containers-runtime.md)); on other systems it
  leaves out `crannog-macos`, which needs cgo.
- **End-to-end test:** `e2e/smoke.sh` runs on a Mac with Apple Containers
  against the real `~/.crannog` and removes the state of its temporary
  repository afterwards.

## Alternatives

- **`main.go` and `cmd/` in the root, the helper in its own directory:**
  only `crannog` is in the root, the helper is the exception.
- **Go's common layout `cmd/<binary>/` with Cobra in `internal/cli/`:**
  `cmd/` would no longer mean Cobra commands, and the commands move away
  from their binary.
- **Commands in `package main`:** `crannog/` grows with every command.
- **One binary that acts as the helper when called as
  `git-remote-crannog`:** `go install` cannot create the second name.
- **One module per binary and one for `internal/`:** the `...` pattern does
  not match packages in nested modules, so each binary needs its own
  `go install`, and every change to `internal/` needs its own tag and a
  version bump in both binaries' modules. It brings no benefit: the linker
  only includes the packages a binary imports.
- **A `CRANNOG_HOME` override or a temporary `HOME` for the smoke test:** a
  new feature, or untested with the `container` CLI.
- **Links without `sudo` in `/opt/homebrew/bin`:** user-writable, but
  crannog does not build on Homebrew.
- **A LaunchAgent adding a directory to the `PATH` of GUI apps:** no `sudo`,
  but it changes the environment of every app.
- **A short name such as `cg`, linked by `install.sh`:** completion and
  help know only `crannog`, and the name can collide with another tool; a
  shell alias has neither problem.

## Consequences

- `go install github.com/hettiger/crannog@latest` installs nothing; a single
  binary is installed with its directory, e.g.
  `github.com/hettiger/crannog/crannog@latest`.
- Products in other languages get their own top-level directory.
- One `go.mod` lists the dependencies of all binaries.
- The smoke test leaves the user's agent homes and approved setups as any
  crannog would.
