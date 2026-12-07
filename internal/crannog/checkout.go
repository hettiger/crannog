package crannog

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/hettiger/crannog/internal/git"
	"github.com/hettiger/crannog/internal/runtime"
	"github.com/hettiger/crannog/internal/session"
	"github.com/hettiger/crannog/internal/setup"
	"github.com/hettiger/crannog/internal/shell"
	"github.com/hettiger/crannog/internal/ui"
)

// sessionScript starts the session command in the agent user's login
// shell (ADR 0025).
const sessionScript = `shell=$(getent passwd "$(id -un)" 2>/dev/null | cut -d: -f7)
exec "${shell:-/bin/sh}" -l -c "$1"`

// waitCommand is what a detached session runs without a command: it only
// waits until it is ended.
const waitCommand = "tail -f /dev/null"

// Checkout opens a session in the crannog of a start branch, building or
// starting the crannog as needed (ADR 0027). args replaces session.command.
// It returns the session's exit code.
func (m *Manager) Checkout(branchArg string, args []string) (int, error) {
	return m.checkout(branchArg, args, false)
}

// CheckoutDetached starts a detached session in the crannog of a start
// branch, building or starting the crannog as needed, and returns while
// the session runs (ADR 0019). The session runs args, or only waits.
func (m *Manager) CheckoutDetached(branchArg string, args []string) error {
	_, err := m.checkout(branchArg, args, true)
	return err
}

func (m *Manager) checkout(branchArg string, args []string, detached bool) (int, error) {
	if err := git.CheckHelper(); err != nil {
		return 0, err
	}
	branch, err := m.Repo.StartBranch(branchArg)
	if err != nil {
		return 0, err
	}
	t, err := m.target(branch)
	if err != nil {
		return 0, err
	}
	if err := m.SelfRepair(); err != nil {
		return 0, err
	}

	src, err := m.readSource(branch)
	if err != nil {
		return 0, err
	}
	if err := m.recordPath(); err != nil {
		return 0, err
	}
	lock, err := m.lock(t)
	if err != nil {
		return 0, err
	}
	defer lock.Unlock()

	built, err := m.ensureRunning(t, src)
	if err == nil && !built {
		err = m.refreshIdle(t)
	}
	var command string
	if err == nil {
		command, err = m.sessionCommand(t, args, detached)
	}
	if err == nil {
		err = m.prepareSession(t)
	}
	var sess *session.Lock
	var name string
	if err == nil {
		// The session file stays locked while the session runs, also by
		// the container CLI if crannog is killed (ADR 0019).
		sess, name, err = t.dir.registerSession(command, detached)
	}
	if err != nil {
		// Without a host directory there is no crannog to stop: a first
		// checkout that did not build removed it.
		if exists, eerr := t.dir.exists(); eerr != nil || exists {
			// Ctrl-C during the stop lets it finish: nothing to warn about.
			if serr := m.stopIdle(t); serr != nil && !errors.Is(serr, ui.ErrInterrupted) {
				m.UI.Warn("%v", serr)
			}
		}
		return 0, err
	}
	lock.Unlock()

	var code int
	var runErr error
	if detached {
		runErr = m.detachSession(t, sess, command)
		if runErr == nil {
			// The session file stays locked by the container CLI in the
			// background, and the crannog keeps running.
			sess.Unlock()
			m.UI.Running("%s runs in the background", ui.Branch(t.branch))
			m.UI.Commands(
				[2]string{"stop", ui.Command("crannog stop " + shell.Quote(t.branch))},
				[2]string{"connect", ui.Command("crannog ssh "+shell.Quote(t.branch)) + "\n" +
					ui.Dim(fmt.Sprintf("or ssh %s from other tools (needs %s in ~/.ssh/config)", t.names.Container, includeLine))},
			)
			return 0, nil
		}
	} else {
		code, runErr = m.runSession(t, sess, command)
	}

	sess.Unlock()
	_ = t.dir.removeSession(name)
	// Ctrl-C during the stop lets it finish: nothing to warn about.
	if err := m.endSession(t); err != nil && !errors.Is(err, ui.ErrInterrupted) {
		m.UI.Warn("%v", err)
	}
	return code, runErr
}

// sessionCommand returns the command a session runs: the arguments after
// --, quoted, or session.command of the crannog's copy. A detached session
// without arguments only waits instead: session.command is usually an
// agent that needs a terminal.
func (m *Manager) sessionCommand(t *target, args []string, detached bool) (string, error) {
	if len(args) > 0 {
		return shell.Join(args), nil
	}
	if detached {
		return waitCommand, nil
	}
	hash, err := t.dir.Hash()
	if err != nil {
		return "", err
	}
	_, cfg, err := m.approvedConfig(hash)
	if err != nil {
		return "", err
	}
	if cfg.Session.Command == "" {
		return "", fmt.Errorf("%s has no session.command; pass a command after --", setup.ConfigFile)
	}
	return cfg.Session.Command, nil
}

// ensureRunning builds, rebuilds or starts the crannog so a session can
// run, and reports whether it built a new crannog. The caller holds the
// lock.
func (m *Manager) ensureRunning(t *target, src *source) (bool, error) {
	hash, err := t.dir.Hash()
	if err != nil {
		return false, err
	}
	if hash == "" {
		// A recorded branch without a hash: the remains of an interrupted
		// build (ADR 0021). A fresh crannog has neither, and nothing to
		// remove: containers, a network or volumes with its names are not
		// from a build crannog knows of, so the user removes them. A first
		// checkout that does not build leaves no host directory behind.
		recorded, err := t.dir.Branch()
		if err != nil {
			return false, err
		}
		if recorded != "" {
			if err := m.remove(t); err != nil {
				return false, err
			}
		} else {
			found, err := m.leftovers(t)
			if err != nil {
				return false, err
			}
			if len(found) > 0 {
				err := fmt.Errorf("cannot check out %s: the following resources already exist\n  %s\nRemove them, then run crannog checkout again",
					t.branch, strings.Join(found, "\n  "))
				return false, errors.Join(err, t.dir.removeAll())
			}
		}
		// Read before the approval, so a broken global configuration
		// neither asks for one nor waits for the build.
		pool, err := m.networkPool()
		if err != nil {
			return false, errors.Join(err, t.dir.removeAll())
		}
		_, hash, err := m.review(t, src, nil, 0, true, false)
		if err != nil {
			return false, errors.Join(err, t.dir.removeAll())
		}
		if err := t.dir.WriteBranch(t.branch); err != nil {
			return false, err
		}
		return true, m.create(t, hash, pool)
	}

	current, err := m.store().Get(hash)
	if err != nil {
		return false, err
	}
	// Containers, the network and the state volume can be made again, the
	// work volume cannot (ADR 0021).
	o, err := m.objects(t)
	if err != nil {
		return false, err
	}
	if !o.work {
		return false, errWorkVolumeMissing(t)
	}
	incomplete := m.noteMissing(t, o)
	sessions, err := t.dir.sessions(true)
	if err != nil {
		return false, err
	}
	c, next, err := m.review(t, src, current, sessions, true, incomplete)
	if err != nil {
		return false, err
	}
	switch c {
	case changeReload:
		if err := m.reload(t, next); err != nil {
			return false, err
		}
	case changeRebuild:
		return false, m.rebuild(t, next, o, true)
	}
	return false, m.start(t, o.status)
}

// refreshIdle refreshes a crannog that existed before this checkout if no
// session runs in it: with sessions, crannog refresh does that when the
// user asks. A failure is only a warning, the session starts anyway
// (ADR 0015). The caller holds the lock.
func (m *Manager) refreshIdle(t *target) error {
	n, err := t.dir.sessions(true)
	if err != nil || n > 0 {
		return err
	}
	if err := m.refresh(t); err != nil {
		m.UI.Warn("Refreshing the crannog of %s failed, the session starts with its previous state: %v", ui.Branch(t.branch), err)
	}
	return nil
}

// lock takes the crannog's lock, waiting for other crannog processes.
func (m *Manager) lock(t *target) (*session.Lock, error) {
	return t.dir.lock(m.waiting(t))
}

// waiting returns the function that says that crannog waits for the lock.
func (m *Manager) waiting(t *target) func() {
	return func() {
		m.UI.Info("Waiting for another crannog command on the crannog of %s", ui.Branch(t.branch))
	}
}

// runSession runs the command in the crannog as the agent user in the
// repository and returns its exit code.
func (m *Manager) runSession(t *target, sess *session.Lock, command string) (int, error) {
	o, args := m.sessionExec(command)
	o.Interactive = true
	o.TTY = m.UI.Interactive()
	// crannog outlives the session to clean up: the runtime does not pass
	// Ctrl-C on, the terminal sends it to the session itself. The session
	// file stays open in the session's process (ADR 0019).
	return m.Runtime.Attach(t.names.Container, o, []*os.File{sess.File()}, args...)
}

// sessionExec returns how every session runs its command in the crannog:
// as the agent user in the repository, in the agent's login shell.
func (m *Manager) sessionExec(command string) (runtime.ExecOptions, []string) {
	o := runtime.ExecOptions{
		User:    AgentUser,
		Workdir: m.Repo.PathInCrannog(),
	}
	return o, []string{"sh", "-c", sessionScript, "crannog", command}
}

// detachSession starts the command in the crannog like runSession, but in
// the background and without a terminal, and does not wait for it.
func (m *Manager) detachSession(t *target, sess *session.Lock, command string) error {
	o, args := m.sessionExec(command)
	return m.Runtime.Detach(t.names.Container, o, []*os.File{sess.File()}, args...)
}

// signalScript ends the programs of the sessions without killing them, so
// they restore the terminals of their sessions. The runtime starts the
// crannog's main process and every command it executes in a process
// session of its own. The script leaves the session of the main process
// alone, whose end would stop the crannog, and its own.
//
// With term, it sends SIGTERM to all other processes. With hup, it hangs
// up those that ignore SIGTERM (bit 0x4000 of SigIgn), as interactive
// shells do, once they have no child process left: a program in the
// foreground of a shell restores the terminal before its session ends.
const signalScript = `sid() { sed 's/.*) //' "/proc/$1/stat" 2>/dev/null | cut -d' ' -f4; }
main=$(sid 1)
self=$(sid $$)
parents=" $(sed -n 's/^PPid:[[:space:]]*//p' /proc/[0-9]*/status 2>/dev/null | tr '\n' ' ')"
for d in /proc/[0-9]*; do
  pid=${d#/proc/}
  s=$(sid "$pid")
  [ -n "$s" ] && [ "$s" != "$main" ] && [ "$s" != "$self" ] || continue
  if [ "$1" = term ]; then
    kill -TERM "$pid" 2>/dev/null
    continue
  fi
  case "$parents" in *" $pid "*) continue ;; esac
  ign=$(sed -n 's/^SigIgn:[[:space:]]*//p' "$d/status" 2>/dev/null)
  [ -n "$ign" ] || continue
  [ $((0x${ign#"${ign%????}"} & 0x4000)) -ne 0 ] && kill -HUP "$pid" 2>/dev/null
done
true`

// sessionPoll is how often endSessions counts the sessions.
var sessionPoll = 500 * time.Millisecond

// endSessions asks the programs in the crannog to end and waits until no
// session runs, without a timeout: nothing is stopped or deleted before,
// so Ctrl-C leaves the crannog as it is (ADR 0019). The caller holds the
// lock.
func (m *Manager) endSessions(t *target) error {
	n, err := t.dir.sessions(true)
	if err != nil || n == 0 {
		return err
	}
	signal := func(mode string) error {
		_, err := m.exec(t.names.Container, runtime.ExecOptions{User: AgentUser}, "sh", "-c", signalScript, "sh", mode)
		return err
	}
	running := fmt.Sprintf("Waiting for %s in the crannog of %s to end (Ctrl-C keeps the crannog as it is)", plural(n, "session", "sessions"), ui.Branch(t.branch))
	done := fmt.Sprintf("%s in the crannog of %s ended", plural(n, "session", "sessions"), ui.Branch(t.branch))
	err = m.UI.Step(running, done, func(ctx context.Context) error {
		if err := signal("term"); err != nil {
			return err
		}
		for {
			n, err := t.dir.sessions(true)
			if err != nil || n == 0 {
				return err
			}
			if err := signal("hup"); err != nil {
				return err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(sessionPoll):
			}
		}
	})
	if err != nil {
		return fmt.Errorf("ending the sessions in the crannog of %s: %w; the crannog stays as it is", t.branch, err)
	}
	return nil
}

// endSession stops the crannog when the last session ended (ADR 0019). A
// crannog destroyed while the session ran has nothing left to stop; its
// host directory is not created again.
func (m *Manager) endSession(t *target) error {
	lock, err := t.dir.lockExisting(m.waiting(t))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, session.ErrReplaced) {
		m.UI.Info("The crannog of %s was destroyed while this session ran", ui.Branch(t.branch))
		return nil
	}
	if err != nil {
		return err
	}
	defer lock.Unlock()
	return m.stopIdle(t)
}

// stopIdle stops the crannog if no session runs. The caller holds the
// lock.
func (m *Manager) stopIdle(t *target) error {
	n, err := t.dir.sessions(true)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	return m.stop(t)
}
