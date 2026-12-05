#!/bin/bash
#
# End-to-end smoke test of crannog on macOS 26 / Apple Silicon with Apple
# Containers. Builds real crannogs from a temporary repository with the
# default preset and checks checkout, sessions, the git causeway (with merge,
# push and refresh), the proxy
# causeway, the shared directory, detached sessions, stop, the SSH causeway,
# apply (reload and rebuild), list, secrets, destroy and self-repair.
#
# Uses the real ~/.crannog: the managed instructions blocks land in your
# agent homes, as with any crannog. The secrets section needs the item
# "crannog keychain" of install.sh in the login keychain and creates
# ~/.crannog/secrets/crannog-secrets.keychain-db if it is missing; it sets
# secrets only for its own repository and crannogs and forgets them again.
# SSH runs with a config of its own that includes ~/.crannog/ssh/config;
# ~/.ssh is not touched. Crannogs are destroyed afterwards; approved setups
# and images are kept, as with crannog destroy.
#
# Run it in a terminal: some steps ask for a setup approval (answer Yes).
#
# Usage: ./smoke.sh <dir with crannog and git-remote-crannog> [--keep]

set -u

BIN="${1:-}"
[ -n "$BIN" ] && [ -x "$BIN/crannog" ] && [ -x "$BIN/git-remote-crannog" ] || {
  echo "usage: $0 <dir with crannog and git-remote-crannog> [--keep]"; exit 1; }
BIN="$(cd "$BIN" && pwd)"
KEEP=0
[ "${2:-}" = --keep ] && KEEP=1
export PATH="$BIN:$PATH"

PASS=0
FAIL=0
# The cleanup deletes $WORK: it must be the directory mktemp created. Bash
# 3.2 treats `cd ""` as `cd .`, so a failed mktemp must stop the script.
WORK="$(mktemp -d -t crannog-smoke)" || { echo "error: mktemp failed" >&2; exit 1; }
[ -n "$WORK" ] && [ -d "$WORK" ] || { echo "error: mktemp returned '$WORK'" >&2; exit 1; }
WORK="$(cd -P -- "$WORK" && pwd -P)" || exit 1
case "$WORK" in
  */crannog-smoke.*) ;;
  *) echo "error: unexpected temporary directory '$WORK'" >&2; exit 1 ;;
esac
REPO="$WORK/code/smoke-app"

say()  { printf '\n\033[1m== %s\033[0m\n' "$*"; }
info() { printf '   info: %s\n' "$*"; }
find_() { printf '   \033[33mFIND\033[0m %s\n' "$*"; }

# check <description> <expect: ok|fail> <command...>
check() {
  desc="$1"; expect="$2"; shift 2
  if "$@" >"$WORK/last.log" 2>&1; then got=ok; else got=fail; fi
  if [ "$got" = "$expect" ]; then
    PASS=$((PASS + 1)); printf '   \033[32mPASS\033[0m %s\n' "$desc"
  else
    FAIL=$((FAIL + 1)); printf '   \033[31mFAIL\033[0m %s (expected %s, got %s)\n' "$desc" "$expect" "$got"
    sed 's/^/        /' "$WORK/last.log" | tail -8
  fi
}

# probe <description> <command...>: reports a finding, no expectation.
probe() {
  desc="$1"; shift
  if "$@" >/dev/null 2>&1; then find_ "$desc? yes"; else find_ "$desc? no"; fi
}

# crannog without a terminal on stdin: never asks.
cn() { (cd "$REPO" && crannog "$@" </dev/null); }
# A command in a session of the crannog of main, without a terminal.
in_main() { cn checkout main -- sh -c "$@"; }
g() { git -C "$REPO" "$@"; }
# has <pattern> <command...>: the command's output (stdout and stderr)
# contains pattern.
has() { pat="$1"; shift; "$@" 2>&1 | grep -q -- "$pat"; }

repo_id() { printf '%s' "$(g rev-parse --path-format=absolute --git-common-dir)" | shasum -a 256 | cut -c1-64; }
remotes() { g remote | grep '^crannog-' || true; }

# status_of <branch>: status and sessions from crannog list, whose rows
# are "<branch> <symbol> <status> <sessions or –> <ssh host>".
status_of() { cn list 2>/dev/null | awk -v b="$1" '$1 == b { print $3, ($4 == "–" ? 0 : $4) }'; }
has_sessions() { [ "$(status_of "$1" | awk '{ print $2 }')" -ge 1 ]; }
is_stopped() { [ "$(status_of "$1")" = 'stopped 0' ]; }
has_remote() { g remote | grep -Fxq -- "$1"; }
fetched_branches() {
  [ "$(g for-each-ref --format='%(refname:short)' "refs/remotes/$1/" | sort | tr '\n' ' ')" = "$1/agent-exp $1/main " ]
}
foreign_remote_checkout() {
  g remote add "$1" https://example.com/x.git && cn checkout -- true
}

wait_until() {
  i=0
  while ! "$@" >/dev/null 2>&1 && [ $i -lt 120 ]; do sleep 1; i=$((i + 1)); done
  "$@" >/dev/null 2>&1
}

# Session in the crannog of a branch that runs until stopped, started by a
# crannog command in the background of this script.
start_bg() {
  (cd "$REPO" && crannog checkout "$1" -- sh -c \
    'touch /tmp/bg-started; while [ ! -e /tmp/bg-stop ]; do sleep 1; done; rm -f /tmp/bg-stop' \
    </dev/null >"$WORK/bg.log" 2>&1) &
  BG=$!
  wait_until has_sessions "$1"
}
stop_bg() { cn checkout "$1" -- touch /tmp/bg-stop >/dev/null 2>&1; wait "$BG" 2>/dev/null; }

cleanup() {
  if [ "$KEEP" = 1 ]; then
    say "Kept. Clean up with:"
    printf '   (cd -- %q && crannog destroy --yes main && crannog destroy --yes feature/smoke)\n' "$REPO"
    printf '   rm -rf -- %q\n' "$WORK"
    return
  fi
  for b in main feature/smoke; do cn destroy --yes "$b" >/dev/null 2>&1; done
  cn secret forget smoke-token -r >/dev/null 2>&1
  rm -rf -- "$WORK"
}
trap cleanup EXIT
trap 'exit 130' INT

# --- Preconditions ------------------------------------------------------------

say "Preconditions"
[ -t 0 ] && [ -t 1 ] || { echo "Run this in a terminal: some steps ask for approval."; exit 1; }
command -v container >/dev/null || { echo "container CLI not found"; exit 1; }
container system status >/dev/null 2>&1 || { echo "Run 'container system start' first"; exit 1; }
info "$(container --version 2>&1 | head -1), macOS $(sw_vers -productVersion), $(git --version)"
info "$(crannog --version)"
check "crannog preset list shows default" ok has '^default *bundled' crannog preset list

mkdir -p "$REPO"
git init -q -b main "$REPO"
g config user.name "Smoke Test"
g config user.email "smoke@crannog.invalid"
echo "hello" >"$REPO/README.md"; g add README.md; g commit -qm "Initial commit"; g tag v1
g switch -qc feature/smoke; echo feature >"$REPO/feature.txt"; g add feature.txt; g commit -qm "Feature"
g switch -q main
echo "SECRET=1" >"$REPO/.env"
ID="$(repo_id)"
REPO_IN="/work$(g rev-parse --show-toplevel)"
info "repository: $REPO (id ${ID:0:8})"
check "crannog list without crannogs" ok has 'No crannogs' cn list

# --- 1. First checkout --------------------------------------------------------

say "1. First checkout (preset default, builds the image; may take minutes)"
SECONDS=0
(cd "$REPO" && crannog checkout -- sh -c 'echo hello-from-crannog; exit 7' </dev/null 2>&1) | tee "$WORK/first.log"
rc=${PIPESTATUS[0]}
info "first checkout took ${SECONDS}s"
check "exit code of the session passed through (7, got $rc)" ok [ "$rc" = 7 ]
check "session output" ok grep -q hello-from-crannog "$WORK/first.log"
check "source printed: preset default" ok grep -q 'main · .crannog/ from preset default' "$WORK/first.log"
check "no approval needed for the preset" fail grep -qi approv "$WORK/first.log"
check "crannog stopped after the session" ok [ "$(status_of main)" = "stopped 0" ]
check "no crannog remote while stopped" ok [ -z "$(remotes)" ]
check "approved setup of the preset stored" ok test -s "$HOME/.crannog/repositories/$ID/approved/latest"
check "managed instructions block in Claude's agent home" ok grep -q 'crannog:begin' "$HOME/.crannog/agents/claude/CLAUDE.md"
for f in codex/AGENTS.md opencode/AGENTS.md pi/AGENTS.md; do
  check "managed instructions block in agents/$f" ok grep -q 'crannog:begin' "$HOME/.crannog/agents/$f"
done

# --- 2. Inside the crannog ----------------------------------------------------

say "2. Inside the crannog"
SECONDS=0
check "warm start and session" ok in_main true
info "warm checkout took ${SECONDS}s"
check "session runs in /work/<host path>" ok in_main '[ "$(pwd)" = "$1" ]' sh "$REPO_IN"
check "session runs as agent" ok in_main '[ "$(id -un)" = agent ]'
check "agent's login shell is zsh" ok in_main '[ "$(getent passwd agent | cut -d: -f7)" = /bin/zsh ]'
check "start branch main checked out" ok in_main '[ "$(git symbolic-ref --short HEAD)" = main ]'
check "other branches as origin/*, tag v1" ok in_main \
  'git rev-parse -q --verify origin/feature/smoke && git rev-parse -q --verify origin/main && git rev-parse -q --verify refs/tags/v1'
check "only main as local branch" ok in_main '[ "$(git for-each-ref --format="%(refname)" refs/heads)" = refs/heads/main ]'
check "untracked .env stayed on the host" fail in_main 'test -e .env'
check "git author mirrored from the host" ok in_main '[ "$(git config user.name)" = "Smoke Test" ] && [ "$(git config user.email)" = smoke@crannog.invalid ]'
check "crannog-proxy in /etc/hosts" ok in_main 'grep -q " crannog-proxy$" /etc/hosts'
check "HTTPS via the proxy to an allowed host" ok in_main 'curl -sS -m 30 -o /dev/null https://api.anthropic.com'
check "example.com blocked" fail in_main 'curl -fsS -m 30 -o /dev/null https://example.com'
check "Node fetch via the proxy" ok in_main \
  'node -e "fetch(\"https://registry.npmjs.org/\").then(()=>process.exit(0),e=>{console.error(e);process.exit(1)})"'
check "sudo apt-get update via the proxy" ok in_main 'sudo apt-get update -qq -o APT::Update::Error-Mode=any'
check "/state/codex and /state/opencode exist" ok in_main 'test -d /state/codex && test -d /state/opencode'
check "/shared is writable" ok in_main 'echo smoke > /shared/smoke'
check "/shared is the repository's shared directory" ok test -f "$HOME/.crannog/repositories/$ID/shared/smoke"
for a in claude codex opencode pi; do
  check "$a in PATH of the session" ok in_main "$a --version"
done
check "CA key not in the crannog" ok in_main '! test -e /etc/crannog/ca.key && test -s /etc/crannog/ca.crt'
check "readiness marker holds the boot id" ok in_main '[ "$(cat /tmp/ready)" = "$(cat /proc/sys/kernel/random/boot_id)" ]'
check "checkout -- passes arguments unchanged" ok has "say hi|it's|\$HOME|" cn checkout -- printf '%s|' 'say hi' "it's" '$HOME'

# --- 3. Git causeway ----------------------------------------------------------

say "3. Git causeway"
start_bg main
REMOTE="$(remotes)"
info "remote while running: ${REMOTE:-none}"
check "remote crannog-<slug> exists while a session runs" ok [ -n "$REMOTE" ]
check "crannog list: running, 1 session" ok [ "$(status_of main)" = "running 1" ]
check "second session without a terminal: warning, no question" ok has 'already running' cn checkout -- true
check "agent commits on main and on a new branch in a worktree" ok in_main \
  'echo agent >agent.txt && git add agent.txt && git commit -qm "Agent change" &&
   git worktree add -q -b agent-exp ../agent-exp origin/main &&
   cd ../agent-exp && echo exp >exp.txt && git add exp.txt && git commit -qm Experiment'
check "git fetch from the crannog" ok g fetch -q "$REMOTE"
check "fetched main and agent-exp" ok fetched_branches "$REMOTE"
check "no remote HEAD tracked" fail g rev-parse -q --verify "refs/remotes/$REMOTE/HEAD"
check "crannog merge fast-forwards the checked-out main" ok cn merge
check "the agent's file is in the worktree" ok test -f "$REPO/agent.txt"
echo user >"$REPO/user.txt"; g add user.txt; g commit -qm "User change"
check "push from the host into the checked-out branch" ok g push -q "$REMOTE" main
check "user's commit checked out in the crannog" ok in_main 'test -f user.txt'
check "agent commits again" ok in_main 'echo side >side.txt && git add side.txt && git commit -qm Side'
g switch -q -c smoke-side
check "crannog merge main moves main without checking it out" ok cn merge main
check "main has the agent's commit, the worktree not" ok \
  sh -c "git -C '$REPO' cat-file -e refs/heads/main:side.txt && ! test -e '$REPO/side.txt'"
g switch -q main
g branch -q -D smoke-side
git init -q --bare "$WORK/upstream.git"
g remote add smoke-up "$WORK/upstream.git"
check "crannog push without an upstream fails" fail cn push
g config branch.main.remote smoke-up
g config branch.main.merge refs/heads/main
check "agent commits a third time" ok in_main 'echo up >up.txt && git add up.txt && git commit -qm Up'
check "crannog push fast-forwards main and pushes it upstream" ok cn push
check "the upstream has main with the agent's commit" ok \
  [ "$(g rev-parse refs/heads/main)" = "$(git -C "$WORK/upstream.git" rev-parse refs/heads/main)" ]
check "the agent's commit is in the worktree" ok test -f "$REPO/up.txt"
g config --unset branch.main.remote
g config --unset branch.main.merge
g remote remove smoke-up
# The crannog's main goes ahead of the user's: a refresh that wrote to it
# would reset or reject the agent's commit.
check "agent commits before the refresh" ok in_main 'echo refresh >refresh.txt && git add refresh.txt && git commit -qm Refresh'
CRANNOG_MAIN="$(in_main 'git rev-parse refs/heads/main')"
g branch smoke-refresh; g tag v2
check "crannog refresh while a session runs" ok has 'Refreshed the crannog of main' cn refresh
check "new branch as origin/*, user's main as origin/main, new tag" ok in_main \
  "git rev-parse -q --verify refs/remotes/origin/smoke-refresh && git rev-parse -q --verify refs/tags/v2 &&
   [ \"\$(git rev-parse refs/remotes/origin/main)\" = $(g rev-parse refs/heads/main) ]"
check "the crannog's main keeps the agent's commit" ok [ "$(in_main 'git rev-parse refs/heads/main')" = "$CRANNOG_MAIN" ]
check "crannog refresh --all refreshes the running crannog" ok has 'Refreshed the crannog of main' cn refresh --all
check "crannog refresh --all with a branch fails" fail cn refresh --all main
check "crannog merge brings the agent's commit after the refresh" ok cn merge
g branch -q -D smoke-refresh
stop_bg main
check "crannog refresh of a stopped crannog only says so" ok has 'the next crannog checkout refreshes it' cn refresh
check "checkout without sessions refreshes: deleted branch gone" ok in_main \
  '! git rev-parse -q --verify refs/remotes/origin/smoke-refresh'
check "crannog stopped after the last session" ok [ "$(status_of main)" = "stopped 0" ]
check "remote removed when stopped" ok [ -z "$(remotes)" ]
check "fetching a stopped crannog fails (helper never starts it)" fail g fetch -q "crannog::${REMOTE#crannog-}"

# --- 4. Self-repair -----------------------------------------------------------

say "4. Killed crannog process and self-repair"
start_bg main
CRANNOG_PID="$(pgrep -f 'crannog checkout main -- sh -c touch /tmp/bg-starte[d]' | head -1)"
info "killing crannog (pid ${CRANNOG_PID:-none})"
[ -n "$CRANNOG_PID" ] && kill -9 "$CRANNOG_PID"
sleep 1
check "the session keeps running without the crannog process" ok [ "$(status_of main)" = "running 1" ]
cn checkout main -- touch /tmp/bg-stop >/dev/null 2>&1
wait_until sh -c "! pgrep -f 'bg-starte[d]' >/dev/null"
check "next crannog call stops the crannog without sessions" ok wait_until is_stopped main
check "and removes its remote" ok [ -z "$(remotes)" ]
g remote add "$REMOTE" "crannog::${REMOTE#crannog-}"
g remote add crannog-mine https://example.com/mine.git
cn list >/dev/null 2>&1
check "stale crannog remote removed" fail has_remote "$REMOTE"
check "user's crannog-* remote with another URL kept" ok has_remote crannog-mine
g remote remove crannog-mine
check "checkout refuses a foreign remote of the crannog's name" fail foreign_remote_checkout "$REMOTE"
g remote remove "$REMOTE"

# --- 5. Detached sessions and stop --------------------------------------------

say "5. Detached sessions and stop"
check "checkout -d returns while its session runs" ok has 'runs in the background' cn checkout -d
check "crannog list: running, 1 session" ok [ "$(status_of main)" = "running 1" ]
check "remote exists while the detached session runs" ok has_remote "$REMOTE"
check "the detached session only waits (tail)" ok in_main \
  'for f in /proc/[0-9]*/comm; do [ "$(cat "$f" 2>/dev/null)" = tail ] && exit 0; done; exit 1'
check "the crannog keeps running after a session next to it" ok [ "$(status_of main)" = "running 1" ]
check "checkout -d with a command" ok cn checkout -d -- sh -c \
  '[ "$(id -un)" = agent ] && [ "$(pwd)" = "$1" ] && touch /tmp/detached-ran; exec sleep 600' sh "$REPO_IN"
check "the command runs in the background, as agent in the repository" ok wait_until in_main 'test -e /tmp/detached-ran'
check "crannog list: 2 sessions" ok [ "$(status_of main)" = "running 2" ]
check "stop ends the sessions without asking" ok cn stop
check "crannog stopped" ok is_stopped main
check "remote removed" ok [ -z "$(remotes)" ]
check "stop of a stopped crannog says so" ok has 'is not running' cn stop main
check "stop without a crannog fails" fail cn stop feature/smoke
check "checkout -d with a command that ends by itself" ok cn checkout -d -- true
check "next crannog call stops the crannog without sessions" ok wait_until is_stopped main

# --- 6. SSH causeway ----------------------------------------------------------

say "6. SSH causeway"
SSH_HOST="$(cn list 2>/dev/null | awk '$1 == "main" { print $5 }')"
info "SSH host: $SSH_HOST"
# The user's side: an include of crannog's config, and a Host * that would
# forward the agent if the crannog's Host block did not forbid it.
SSH_CONFIG="$WORK/ssh_config"
printf 'Include %s/.crannog/ssh/config\nHost *\n  ForwardAgent yes\n' "$HOME" >"$SSH_CONFIG"
in_ssh() { ssh -F "$SSH_CONFIG" -o BatchMode=yes "$SSH_HOST" "$@" </dev/null; }
check "ssh to a stopped crannog fails and names checkout -d" ok has 'crannog checkout -d main' in_ssh true
check "crannog ssh to a stopped crannog fails and names checkout -d" ok has 'crannog checkout -d main' cn ssh
check "crannog open --zed to a stopped crannog fails and names checkout -d" ok has 'crannog checkout -d main' cn open --zed
check "crannog open to a stopped crannog fails and names checkout -d" ok has 'crannog checkout -d main' cn open
check "crannog ssh --host prints the host of a stopped crannog" ok has "^$SSH_HOST\$" cn ssh --host
check "crannog ssh -p prints the repository path" ok has "^$REPO_IN\$" cn ssh -p
check "crannog ssh -Hp prints host and path" ok has "^$SSH_HOST:$REPO_IN\$" cn ssh -Hp
check "crannog ssh --hostpath prints host and path" ok has "^$SSH_HOST:$REPO_IN\$" cn ssh --hostpath
# --copy replaces the clipboard: keep the user's and put it back.
CLIPBOARD="$(pbpaste 2>/dev/null || true)"
copied_host() { cn ssh -H --copy >/dev/null && [ "$(pbpaste)" = "$SSH_HOST" ]; }
copied_hostpath() { cn ssh -cHp >/dev/null && [ "$(pbpaste)" = "$SSH_HOST:$REPO_IN" ]; }
check "crannog ssh -H --copy copies the host to the clipboard" ok copied_host
check "crannog ssh -cHp copies host and path to the clipboard" ok copied_hostpath
printf '%s' "$CLIPBOARD" | pbcopy
check "checkout -d starts the crannog" ok cn checkout -d
check "crannog open fails if nothing answers, and names the URL" ok has 'nothing answers on https://[0-9.]*$' cn open
check "crannog open --insecure --port names its URL" ok has 'nothing answers on http://[0-9.]*:8000$' cn open --insecure --port 8000
check "crannog open -c checks the server too" ok has 'nothing answers on https://' cn open -c
# crannog ssh runs ssh with your ~/.ssh/config: with the Include it
# connects, without it it names the line to add.
ssh_exit_code() { cn ssh -- sh -c 'exit 3'; [ $? -eq 3 ]; }
if ssh -G "$SSH_HOST" 2>/dev/null | grep -q '^proxycommand .* ssh-proxy '; then
  info "~/.ssh/config includes crannog's config"
  check "crannog ssh runs the command in the repository" ok has "^$REPO_IN\$" cn ssh -- pwd
  check "crannog ssh passes the arguments unchanged" ok has '^\[a b\]\[\$HOME\]$' cn ssh -- printf '[%s]' 'a b' '$HOME'
  check "crannog ssh exits with the command's exit code" ok ssh_exit_code
  CLIPBOARD="$(pbpaste 2>/dev/null || true)"
  copied_zed() { cn open -c --zed >/dev/null && [ "$(pbpaste)" = "zed://ssh/$SSH_HOST$REPO_IN" ]; }
  check "crannog open -c --zed copies Zed's URL without opening Zed" ok copied_zed
  printf '%s' "$CLIPBOARD" | pbcopy
else
  info "~/.ssh/config does not include crannog's config"
  check "crannog ssh names the Include line" ok has 'Include ~/.crannog/ssh/config' cn ssh -- true
  check "crannog open --zed names the Include line" ok has 'Include ~/.crannog/ssh/config' cn open --zed
  check "crannog open -c --zed names the Include line too" ok has 'Include ~/.crannog/ssh/config' cn open -c --zed
fi
check "ssh runs as agent" ok in_ssh '[ "$(id -un)" = agent ]'
check "the session has the proxy variables and the image's PATH" ok in_ssh \
  '[ "$HTTPS_PROXY" = http://crannog-proxy:8080 ] && command -v claude'
check "the network works through the proxy" ok in_ssh 'curl -fsS -m 30 -o /dev/null https://registry.npmjs.org/'
check "no agent forwarding despite ForwardAgent yes" ok in_ssh '[ -z "${SSH_AUTH_SOCK:-}" ]'
check "the repository is there" ok in_ssh "git -C '$REPO_IN' rev-parse --verify -q HEAD"
echo scp >"$WORK/scp.txt"
check "scp into the crannog" ok scp -q -F "$SSH_CONFIG" -o BatchMode=yes "$WORK/scp.txt" "$SSH_HOST:/tmp/scp.txt"
check "sftp out of the crannog" ok sftp -q -F "$SSH_CONFIG" -o BatchMode=yes -b - "$SSH_HOST" <<<"get /tmp/scp.txt $WORK/sftp.txt"
check "the file made the round trip" ok cmp "$WORK/scp.txt" "$WORK/sftp.txt"
check "an SSH connection is not a session" ok [ "$(status_of main)" = "running 1" ]
# crannog open -c reaches a server in the crannog from the Mac and copies
# its URL, without opening a browser.
cn checkout -d -- node -e 'require("http").createServer((q, s) => s.end("hello")).listen(8000)' >/dev/null 2>&1
CLIPBOARD="$(pbpaste 2>/dev/null || true)"
check "crannog open -c reaches the crannog's server" ok wait_until cn open -c --insecure --port 8000
check "and prints its URL" ok has '^http://[0-9.]*:8000$' cn open -c --insecure --port 8000
check "and copies it" ok has '^http://[0-9.]*:8000$' pbpaste
printf '%s' "$CLIPBOARD" | pbcopy
in_ssh 'sleep 600' >/dev/null 2>&1 &
SSH_BG=$!
sleep 2
check "crannog stop ends the SSH connection" ok cn stop
check "the ssh process ended" ok wait_until sh -c "! kill -0 $SSH_BG"
wait "$SSH_BG" 2>/dev/null
check "crannog stopped" ok is_stopped main

# --- 7. Setup changes ---------------------------------------------------------

say "7. preset publish, approvals, apply"
check "preset publish default writes .crannog/" ok cn preset publish default
check "preset publish asks before replacing (no terminal: error)" fail cn preset publish default
check "content equal to the preset needs no approval" ok has 'up to date' cn apply
perl -i -pe 's/^(        - "deb.debian.org")$/$1\n        - "example.com"/' "$REPO/.crannog/iron-proxy.yaml"
check "changed setup without a terminal: approval error" fail cn apply
check "--yes does not approve" fail cn apply --yes

say "   APPROVE: crannog apply shows the diff (example.com added; press q if it opens in a pager). Answer Yes."
(cd "$REPO" && crannog apply)
check "approved: proxy config written (crannog stopped, no reload)" ok \
  grep -q example.com "$HOME/.crannog/repositories/$ID/crannogs/"*/proxy/iron-proxy.yaml
check "example.com reachable after the next start" ok in_main 'curl -fsS -m 30 -o /dev/null https://example.com'

start_bg main
perl -i -ne 'print unless /^        - "example.com"$/' "$REPO/.crannog/iron-proxy.yaml"
check "removing it again is a known content: no question" ok cn apply
check "running session continued (reload, no rebuild)" ok [ "$(status_of main)" = "running 1" ]
check "example.com blocked again without restart" fail in_main 'curl -fsS -m 30 -o /dev/null https://example.com'

perl -i -pe 's/^env:$/env:\n  SMOKE_VAR: "from-config"/' "$REPO/.crannog/config.yml"
check "rebuild with a running session needs a confirmation (no terminal: error)" fail cn apply
say "   APPROVE: crannog apply shows the diff (SMOKE_VAR; press q if it opens in a pager) and says the running session ends. Answer Yes."
(cd "$REPO" && crannog apply)
wait "$BG" 2>/dev/null
check "rebuilt crannog stays stopped" ok [ "$(status_of main)" = "stopped 0" ]
check "new env after the rebuild" ok in_main '[ "$SMOKE_VAR" = from-config ]'
check "repository survived the rebuild" ok in_main 'test -f agent.txt && git rev-parse -q --verify agent-exp'
check "git causeway works after the rebuild" ok \
  in_main "[ \"\$(git rev-parse HEAD)\" = $(g rev-parse refs/heads/main) ]"

g add .crannog; g commit -qm "Add crannog setup"
check "committed setup: same content, no question" ok has 'up to date' cn apply
g switch -q feature/smoke
check "setup of a branch that is not checked out is read from its commit" ok has 'main · .crannog/ from main (commit' cn apply main
g switch -q main

# --- 8. Second crannog, list --------------------------------------------------

say "8. A second crannog"
SECONDS=0
check "checkout feature/smoke (preset, image cached)" ok cn checkout feature/smoke -- sh -c '[ "$(git symbolic-ref --short HEAD)" = feature/smoke ]'
info "second crannog took ${SECONDS}s"
check "crannog list shows feature/smoke" ok has '^feature/smoke' cn list
check "feature/smoke shares /shared with main, across main's rebuild" ok \
  cn checkout feature/smoke -- sh -c '[ "$(cat /shared/smoke)" = smoke ] && rm /shared/smoke'
check "crannog list shows main" ok has '^main' cn list

# --- 9. Secrets ---------------------------------------------------------------

say "9. Secrets"
# secret_set <value> <name> <flags...>: the value from a pipe.
secret_set() { v="$1"; shift; (cd "$REPO" && printf '%s\n' "$v" | crannog secret set "$@"); }
PROXY="crannog-${ID:0:8}-${REMOTE#crannog-}-proxy"
proxy_secret() { container exec "$PROXY" cat "/run/secrets/$1"; }
if security find-generic-password -s "crannog keychain" -a crannog >/dev/null 2>&1; then
  start_bg main
  check "the proxy has a tmpfs for secrets" ok \
    container exec "$PROXY" sh -c 'grep -q "^[^ ]* /run/secrets tmpfs " /proc/mounts'
  check "secret set -r from a pipe" ok secret_set repo-value smoke-token -r
  check "the running proxy got it" ok [ "$(proxy_secret smoke-token)" = repo-value ]
  # $(...) drops a trailing newline, the byte count does not.
  check "without the newline" ok [ "$(proxy_secret smoke-token | wc -c | tr -d ' ')" = 10 ]
  check "readable by the proxy's user only" ok \
    container exec "$PROXY" sh -c '[ "$(stat -c %a /run/secrets/smoke-token)" = 600 ]'
  check "secret set -c main overrides it" ok secret_set crannog-value smoke-token -c main
  check "the running proxy uses the crannog's level" ok [ "$(proxy_secret smoke-token)" = crannog-value ]
  check "secret list shows the levels" ok has '^smoke-token *crannog *repository' cn secret list
  check "secret list <name> shows where" ok has 'smoke-app, main *crannog' cn secret list smoke-token
  check "values are not in the crannog's state on the host" fail \
    grep -rqF crannog-value "$HOME/.crannog/repositories/$ID" "$HOME/.crannog/secrets"
  check "secret forget -c main" ok has 'now uses smoke-token of' cn secret forget smoke-token -c main
  check "the running proxy is back to the repository's level" ok [ "$(proxy_secret smoke-token)" = repo-value ]
  stop_bg main
  start_bg main
  check "a proxy that starts gets its secrets" ok [ "$(proxy_secret smoke-token)" = repo-value ]
  stop_bg main
  check "a secret of feature/smoke only" ok secret_set feature-value smoke-only -c feature/smoke
  # Not -g: that could forget a global secret of the user's.
  check "secret forget of a level without it fails" fail cn secret forget smoke-only -r
else
  info "skipped: no item \"crannog keychain\" in the login keychain (install.sh adds it)"
fi

# --- 10. Destroy --------------------------------------------------------------

say "10. Destroy"
check "destroy without a terminal and without --yes fails" fail cn destroy main
check "crannog still stopped" ok [ "$(status_of main)" = "stopped 0" ]
check "destroy main" ok cn destroy --yes main
NAME="crannog-${ID:0:8}-${REMOTE#crannog-}"
check "containers deleted" fail has "^$NAME" container list --all --quiet
check "volumes deleted" fail has "^$NAME" container volume list --quiet
check "network deleted" fail has "^$NAME" container network list --quiet
check "host directory deleted" fail test -d "$HOME/.crannog/repositories/$ID/crannogs/${REMOTE#crannog-}"
check "destroy of a missing crannog fails" fail cn destroy --yes main
check "destroy feature/smoke" ok cn destroy --yes feature/smoke
check "crannog list empty" ok has 'No crannogs' cn list
if security find-generic-password -s "crannog keychain" -a crannog >/dev/null 2>&1; then
  check "destroy forgot the crannog's own secret" fail cn secret list smoke-only
  check "secret forget -r" ok cn secret forget smoke-token -r
  check "nothing of this repository is left" fail cn secret list smoke-token
fi

# --- Manual -------------------------------------------------------------------

say "Optional manual checks (not automated)"
cat <<EOF
   Interactive session with a TTY (Claude Code by default):
     cd $REPO && crannog checkout
   Shell:  crannog checkout -- zsh
   A detached session survives its terminal: run in a new terminal window
     cd $REPO && crannog checkout -d
   close the window, then here: crannog list (running, 1 session), crannog stop
   SSH: add "Include ~/.crannog/ssh/config" at the top of ~/.ssh/config,
   run cd $REPO && crannog checkout -d, then
     crannog ssh                (a login shell in the repository, with a TTY)
     crannog ssh -- claude      (a command with a TTY)
     crannog open --zed         (opens the repository in Zed)
   Browser: a server on port 8000 in the crannog, then open it:
     crannog checkout -d -- node -e 'require("http").createServer((q, s) => s.end("hello")).listen(8000)'
     crannog open --insecure --port 8000   (the browser shows hello)
   OpenCode reads AGENTS.md from OPENCODE_CONFIG_DIR? Ask it in a session:
     crannog checkout -- opencode run "Quote the crannog section of your instructions"
   Run with --keep to try these before the cleanup.
EOF

say "Summary: $PASS passed, $FAIL failed"
echo "   Images are kept. List them with: container image list | grep crannog-"
[ "$FAIL" -eq 0 ]
