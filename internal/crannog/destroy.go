package crannog

import (
	"context"
	"fmt"

	"github.com/hettiger/crannog/internal/ui"
)

// Destroy destroys the crannog of a start branch after asking for
// confirmation (ADR 0015, ADR 0027). The branch does not need to exist
// anymore.
func (m *Manager) Destroy(branchArg string) error {
	t, err := m.crannogOf(branchArg)
	if err != nil {
		return err
	}
	if err := m.SelfRepair(); err != nil {
		return err
	}

	lock, err := m.lock(t)
	if err != nil {
		return err
	}
	defer lock.Unlock()

	sessions, err := t.dir.sessions(true)
	if err != nil {
		return err
	}
	hash, err := t.dir.Hash()
	if err != nil {
		return err
	}
	o, err := m.objects(t)
	if err != nil {
		return err
	}
	// Work is in the work volume of a crannog that was built. Without
	// either, nothing can be lost and nothing is asked (ADR 0015).
	if sessions > 0 || (hash != "" && o.work) {
		if err := m.confirmDestroy(t, sessions); err != nil {
			return err
		}
	}

	if err := m.endSessions(t); err != nil {
		return err
	}
	// Everything goes in the step: Ctrl-C lets the step finish, and a
	// removed crannog must not leave its secrets or host directory.
	return m.UI.Step("Destroying the crannog of "+ui.Branch(t.branch), "Destroyed the crannog of "+ui.Branch(t.branch), func(context.Context) error {
		if err := m.remove(t); err != nil {
			return err
		}
		// The crannog's own secrets go with it (ADR 0033).
		if err := m.deleteCrannogSecrets(t); err != nil {
			m.UI.Warn("The secrets of the crannog of %s stay in crannog's keychain: %v", t.branch, err)
		}
		return t.dir.removeAll()
	})
}

// crannogOf returns the crannog of a start branch, by default the
// checked-out one. The crannog must exist, the branch does not need to
// anymore.
func (m *Manager) crannogOf(branchArg string) (*target, error) {
	t, err := m.branchTarget(branchArg)
	if err != nil {
		return nil, err
	}
	exists, err := t.dir.exists()
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("there is no crannog for %s", t.branch)
	}
	return t, nil
}

// confirmDestroy says what destroying the crannog deletes and asks for
// confirmation. It does not look into the crannog (ADR 0015).
func (m *Manager) confirmDestroy(t *target, sessions int) error {
	m.UI.Warn("Commits that are not in your repository and uncommitted changes in the crannog of %s are lost", ui.Bold(t.branch))
	if sessions > 0 {
		m.UI.Warn("%s running in this crannog %s", plural(sessions, "session", "sessions"), pluralWord(sessions, "ends", "end"))
	}
	return m.UI.AskConfirmation(fmt.Sprintf("Destroy the crannog of %s?", t.branch))
}
