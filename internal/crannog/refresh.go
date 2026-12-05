package crannog

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/hettiger/crannog/internal/git"
	"github.com/hettiger/crannog/internal/session"
	"github.com/hettiger/crannog/internal/ui"
)

// Refresh brings the local branches and new tags of the repository into
// the running crannog of a start branch, also while sessions run
// (crannog refresh, ADR 0015). A stopped crannog is not started: the next
// checkout refreshes it.
func (m *Manager) Refresh(branchArg string) error {
	if err := git.CheckHelper(); err != nil {
		return err
	}
	t, err := m.crannogOf(branchArg)
	if err != nil {
		return err
	}
	// A crannog without a session is stopped first, as by every command
	// that repairs (ADR 0019).
	if err := m.SelfRepair(); err != nil {
		return err
	}
	running, err := m.refreshIfRunning(t)
	if errors.Is(err, errDestroyedMeanwhile) {
		return fmt.Errorf("there is no crannog for %s", t.branch)
	}
	if err != nil {
		return err
	}
	if !running {
		m.UI.Info("The crannog of %s is not running; the next crannog checkout refreshes it", ui.Branch(t.branch))
	}
	return nil
}

// RefreshAll refreshes every running crannog of the repository like
// Refresh. It goes on after a failure and fails if one failed.
func (m *Manager) RefreshAll() error {
	if err := git.CheckHelper(); err != nil {
		return err
	}
	if err := m.SelfRepair(); err != nil {
		return err
	}
	// Sorted by start branch.
	branches, err := m.StartBranches()
	if err != nil {
		return err
	}
	var refreshed int
	var failed []string
	for _, b := range branches {
		t, err := m.target(b)
		var running bool
		if err == nil {
			running, err = m.refreshIfRunning(t)
		}
		// Like a stopped crannog, one destroyed meanwhile is skipped.
		if errors.Is(err, errDestroyedMeanwhile) {
			continue
		}
		if err != nil {
			m.UI.Warn("Refreshing the crannog of %s failed: %v", ui.Branch(b), err)
			failed = append(failed, b)
			continue
		}
		if running {
			refreshed++
		}
	}
	switch {
	case len(failed) > 0:
		return fmt.Errorf("refreshing failed for the %s of %s", pluralWord(len(failed), "crannog", "crannogs"), strings.Join(failed, ", "))
	case refreshed == 0:
		m.UI.Info("No crannog of this repository is running; the next crannog checkout of a branch refreshes its crannog")
	}
	return nil
}

// errDestroyedMeanwhile is returned by refreshIfRunning for a crannog
// destroyed while it waited for the lock, perhaps checked out anew.
var errDestroyedMeanwhile = errors.New("the crannog was destroyed meanwhile")

// refreshIfRunning refreshes the crannog under its lock if it runs, and
// reports whether it did.
func (m *Manager) refreshIfRunning(t *target) (bool, error) {
	// The lock must not create the host directory again if destroy removed
	// it meanwhile.
	lock, err := t.dir.lockExisting(m.waiting(t))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, session.ErrReplaced) {
		return false, errDestroyedMeanwhile
	}
	if err != nil {
		return false, err
	}
	defer lock.Unlock()
	hash, err := t.dir.Hash()
	if err != nil || hash == "" {
		// An interrupted build has nothing to refresh.
		return false, err
	}
	st, err := m.status(t.names)
	if err != nil || !st.running() {
		return false, err
	}
	return true, m.refresh(t)
}

// refresh pushes the local branches of the repository to the running
// crannog as origin/* and adds the tags it does not have. The caller
// holds the lock.
func (m *Manager) refresh(t *target) error {
	return m.UI.StepWithOutput("Refreshing the crannog of "+ui.Branch(t.branch), "Refreshed the crannog of "+ui.Branch(t.branch), func() error {
		return git.RefreshCrannog(m.Repo.Dir, t.names.URL, m.UI.Out)
	})
}
