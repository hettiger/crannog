# Install

- **Status:** Implemented
- **Use cases:** [autonomous-agent](../use-cases/autonomous-agent.md)
- **Decisions:** [0006](../decisions/0006-repository-layout.md), [0030](../decisions/0030-seatbelt.md), [0033](../decisions/0033-proxy-secrets.md), [0038](../decisions/0038-crannog-macos.md)

## Summary

`install.sh` installs or updates crannog: the binaries, symlinks in
`/usr/local/bin`, its man page, and what crannog cannot set up itself in
Seatbelt.

## Usage

```sh
curl -fsSL https://raw.githubusercontent.com/hettiger/crannog/main/install.sh | bash
```

From a checkout, to install its code:

```sh
make install          # ./install.sh --local
```

`make install INSTALL_FLAGS=` runs it without `--local`.

## Behavior

1. Fails on an unknown argument, and with `--local` unless the script is a
   file in a checkout of crannog (not piped into `bash`). Fails unless it
   runs on macOS on Apple Silicon with `go` in `PATH`, and unless the
   Xcode Command Line Tools are installed (`xcode-select -p`), pointing
   to `xcode-select --install`: `crannog-macos` is built with cgo, which
   needs their C compiler.
2. Runs `go install github.com/hettiger/crannog/...@latest`; with
   `--local`, `go install ./...` in the script's checkout, with the version
   from `git describe` like `make build`; both with `CGO_ENABLED=1`. The
   binaries `crannog`, `git-remote-crannog` and `crannog-macos` land in
   `GOBIN`, or `bin` of the first `GOPATH` entry; neither has to be in
   `PATH`, and it fails if one is missing afterwards.
3. Adds the generic password "crannog keychain" (account `crannog`) with a
   random value to the login keychain, unless it exists: the password of
   crannog's own keychain for secrets. Seatbelt leaves the login keychain
   read-only for crannog. The value goes through the stdin of
   `security -i`, never through arguments.
4. Links `crannog` and `git-remote-crannog` into `/usr/local/bin`, so that
   git clients without the shell's `PATH` (GUI apps) find the helper;
   crannog finds `crannog-macos` next to itself, through its link:
   - a link that already points to the installed binary stays;
   - a symlink to a binary of the same name elsewhere is replaced;
   - any other file there stops the script with a message;
   - if `go install` puts the binaries into `/usr/local/bin` itself, there
     is nothing to link.

   Without `sudo` if `/usr/local/bin` exists and is writable. Otherwise it
   asks on the terminal whether to use `sudo` for the links (and for
   creating `/usr/local/bin`); declined, failed, or without a terminal, it
   prints the commands instead.
5. Installs the man page that `crannog man` prints as
   `/usr/local/share/man/man1/crannog.1`, where `man crannog` finds it,
   unless the one there is the same. Without `sudo` if the directory can be
   created and written; otherwise like the links, asking for `sudo` or
   printing the commands. If `crannog man` fails, or something other than
   a file is in the way, it warns and leaves the man page out.

Everything runs from one function at the end of the script, so a partly
downloaded script does nothing. Running it again updates crannog.
