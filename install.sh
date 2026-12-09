#!/bin/bash
#
# Installs or updates crannog:
#
#   curl -fsSL https://raw.githubusercontent.com/hettiger/crannog/main/install.sh | bash
#
# or from a checkout, with the code of that checkout (make install):
#
#   ./install.sh --local
#
# 1. go install github.com/hettiger/crannog/...@latest, or with --local
#    go install ./... in the checkout of this script, with the version from
#    git describe like make build. With cgo, for crannog-macos, so it needs
#    the Xcode Command Line Tools, which are checked first.
# 2. The item "crannog keychain" in the login keychain, if it is missing: the
#    password of crannog's keychain for secrets. crannog runs in Seatbelt,
#    which leaves the login keychain read-only, so this step happens here.
# 3. Symlinks to crannog and git-remote-crannog in /usr/local/bin, so that
#    git clients that do not load the shell's PATH (GUI apps such as Fork)
#    find the helper. Without sudo if /usr/local/bin is writable; otherwise
#    with sudo after asking, or the commands are printed instead.
# 4. The man page that crannog man prints, as crannog.1 in
#    /usr/local/share/man/man1, where man finds it, if it differs from the
#    one there; with sudo like the links. A failing crannog man only warns.
#
# Running it again updates crannog and leaves what is in place unchanged.

set -eu

BIN_DIR="/usr/local/bin"
MAN_DIR="/usr/local/share/man/man1"
# BINARIES are linked into BIN_DIR; crannog finds crannog-macos next to
# itself.
BINARIES="crannog git-remote-crannog"
INSTALLED="$BINARIES crannog-macos"
KEYCHAIN_SERVICE="crannog keychain"
KEYCHAIN_ACCOUNT="crannog"
LOGIN_KEYCHAIN="$HOME/Library/Keychains/login.keychain-db"
MODULE="github.com/hettiger/crannog"
# LOCAL_DIR is the checkout to install with --local, empty otherwise.
LOCAL_DIR=""

fail() { printf 'crannog install: %s\n' "$*" >&2; exit 1; }
say()  { printf '%s\n' "$*"; }

# ask <question>: yes unless the answer starts with n. Reads the terminal,
# since stdin is the script when it is piped into bash. No terminal: no.
ask() {
  (: </dev/tty) 2>/dev/null || return 1
  printf '%s [Y/n] ' "$1" >/dev/tty
  read -r answer </dev/tty || return 1
  case "$answer" in n*|N*) return 1 ;; esac
}

# go_bin_dir: where go install puts binaries, GOBIN or the first GOPATH's bin.
go_bin_dir() {
  dir="$(go env GOBIN)"
  if [ -z "$dir" ]; then
    gopath="$(go env GOPATH)"
    dir="${gopath%%:*}/bin"
  fi
  printf '%s\n' "$dir"
}

# link_state <name> <target>: ok if BIN_DIR/<name> is a symlink to <target>,
# replace if it is a symlink to another crannog binary of that name or is
# missing, foreign otherwise.
link_state() {
  link="$BIN_DIR/$1"
  if [ -L "$link" ]; then
    current="$(readlink "$link")"
    if [ "$current" = "$2" ]; then echo ok
    elif [ "$(basename "$current")" = "$1" ]; then echo replace
    else echo foreign
    fi
  elif [ -e "$link" ]; then echo foreign
  else echo replace
  fi
}

# checkout_dir: the crannog checkout this script is in, for --local. Piped
# into bash, the script has no file and so no checkout.
checkout_dir() {
  src="${BASH_SOURCE[0]:-}"
  [ -n "$src" ] && [ -f "$src" ] \
    || fail "--local needs install.sh run from a checkout, not piped into bash"
  dir="$(cd -P -- "$(dirname -- "$src")" && pwd -P)"
  grep -qx "module $MODULE" "$dir/go.mod" 2>/dev/null \
    || fail "--local: $dir is not a checkout of crannog"
  printf '%s\n' "$dir"
}

install_binaries() {
  if [ -n "$LOCAL_DIR" ]; then
    say "Installing crannog from $LOCAL_DIR with go install ..."
    version="$(git -C "$LOCAL_DIR" describe --tags --always --dirty 2>/dev/null || echo dev)"
    (cd "$LOCAL_DIR" && CGO_ENABLED=1 go install -ldflags "-X $MODULE/crannog/cmd.version=$version" ./...)
  else
    say "Installing crannog with go install ..."
    CGO_ENABLED=1 go install "$MODULE/...@latest"
  fi
  GO_BIN="$(go_bin_dir)"
  for b in $INSTALLED; do
    [ -x "$GO_BIN/$b" ] || fail "$GO_BIN/$b is missing after go install"
  done
  say "Installed $("$GO_BIN/crannog" --version 2>/dev/null || echo crannog) in $GO_BIN"
}

install_links() {
  if [ "$GO_BIN" -ef "$BIN_DIR" ]; then
    say "go install put the binaries into $BIN_DIR itself"
    return
  fi
  todo=""
  for b in $BINARIES; do
    case "$(link_state "$b" "$GO_BIN/$b")" in
      ok) ;;
      replace) todo="$todo $b" ;;
      foreign) fail "$BIN_DIR/$b exists and is not a symlink to crannog: remove it and run this again" ;;
    esac
  done
  if [ -z "$todo" ]; then
    say "Symlinks in $BIN_DIR are in place"
    return
  fi

  if [ -d "$BIN_DIR" ] && [ -w "$BIN_DIR" ]; then
    for b in $todo; do ln -sfn "$GO_BIN/$b" "$BIN_DIR/$b"; done
    say "Linked$todo in $BIN_DIR"
    return
  fi

  say ""
  say "$BIN_DIR is not writable for you. crannog links$todo there, so that"
  say "git clients that do not load your shell's PATH (GUI apps) find the helper."
  if ask "Create the symlinks with sudo?" && sudo_links "$todo"; then
    say "Linked$todo in $BIN_DIR"
  else
    say "Skipped. Create them yourself:"
    [ -d "$BIN_DIR" ] || say "  sudo mkdir -p $BIN_DIR"
    for b in $todo; do say "  sudo ln -sfn \"$GO_BIN/$b\" $BIN_DIR/$b"; done
  fi
}

# sudo_links <names>: links them with sudo; fails if sudo does, e.g. for a
# user who is no administrator.
sudo_links() {
  if [ ! -d "$BIN_DIR" ]; then
    sudo mkdir -p "$BIN_DIR" || return 1
  fi
  for b in $1; do
    sudo ln -sfn "$GO_BIN/$b" "$BIN_DIR/$b" || return 1
  done
}

install_man_page() {
  # The man page before it is installed. Global, not local: the EXIT trap
  # removes it after the function returned.
  MAN_TMP="$(mktemp)"
  trap 'rm -f "$MAN_TMP"' EXIT
  target="$MAN_DIR/crannog.1"
  if ! "$GO_BIN/crannog" man >"$MAN_TMP" 2>/dev/null || [ ! -s "$MAN_TMP" ]; then
    say "Warning: crannog man failed; the man page is not installed"
    return
  fi
  if [ -f "$target" ] && cmp -s "$MAN_TMP" "$target"; then
    say "The man page in $MAN_DIR is up to date"
    return
  fi
  if [ -e "$target" ] && { [ -L "$target" ] || [ ! -f "$target" ]; }; then
    say "Warning: $target is not a file crannog installed; the man page is not installed"
    return
  fi

  if mkdir -p "$MAN_DIR" 2>/dev/null && [ -w "$MAN_DIR" ]; then
    install -m 644 "$MAN_TMP" "$target"
    say "Installed the man page in $MAN_DIR (man crannog)"
    return
  fi

  say ""
  say "$MAN_DIR is not writable for you. crannog installs its man page there,"
  say "so that man crannog finds it."
  if ask "Install the man page with sudo?" \
      && sudo mkdir -p "$MAN_DIR" && sudo install -m 644 "$MAN_TMP" "$target"; then
    say "Installed the man page in $MAN_DIR (man crannog)"
  else
    say "Skipped. Install it yourself:"
    say "  sudo mkdir -p $MAN_DIR"
    say "  crannog man | sudo tee $target >/dev/null"
  fi
}

install_keychain_item() {
  if security find-generic-password -s "$KEYCHAIN_SERVICE" -a "$KEYCHAIN_ACCOUNT" >/dev/null 2>&1; then
    say "\"$KEYCHAIN_SERVICE\" is in your login keychain"
    return
  fi
  password="$(openssl rand -hex 32)"
  # On the stdin of security -i: the password appears in no process's arguments.
  printf 'add-generic-password -s "%s" -a "%s" -l "%s" -w %s "%s"\n' \
    "$KEYCHAIN_SERVICE" "$KEYCHAIN_ACCOUNT" "$KEYCHAIN_SERVICE" "$password" "$LOGIN_KEYCHAIN" \
    | security -i >/dev/null
  security find-generic-password -s "$KEYCHAIN_SERVICE" -a "$KEYCHAIN_ACCOUNT" >/dev/null 2>&1 \
    || fail "could not add \"$KEYCHAIN_SERVICE\" to your login keychain"
  say "Added \"$KEYCHAIN_SERVICE\" to your login keychain: the password of crannog's keychain for secrets"
}

main() {
  for arg in "$@"; do
    case "$arg" in
      --local) LOCAL_DIR="$(checkout_dir)" ;;
      *) fail "unknown argument $arg (usage: install.sh [--local])" ;;
    esac
  done

  [ "$(uname -s)" = "Darwin" ] && [ "$(uname -m)" = "arm64" ] \
    || fail "crannog runs on macOS on Apple Silicon only"
  command -v go >/dev/null 2>&1 || fail "go is missing: install Go from https://go.dev/dl/ and run this again"
  # crannog-macos is built with cgo, which needs their C compiler.
  xcode-select -p >/dev/null 2>&1 \
    || fail "the Xcode Command Line Tools are missing: install them with xcode-select --install and run this again"

  install_binaries
  # The item first: the links may stop at a file that is in the way.
  install_keychain_item
  install_links
  install_man_page

  case ":$PATH:" in
    *":$BIN_DIR:"*) ;;
    *) say "Note: $BIN_DIR is not in your PATH" ;;
  esac
  say "Done. Run crannog --help to get started."
}

# Everything runs from here, so a partly downloaded script does nothing.
main "$@"
