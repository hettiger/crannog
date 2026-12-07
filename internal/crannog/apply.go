package crannog

import (
	"fmt"
)

// Apply applies changes to .crannog/ to the crannog of a start branch
// without opening a session (ADR 0027). A rebuilt crannog stays stopped
// until the next session.
func (m *Manager) Apply(branchArg string) error {
	branch, err := m.Repo.StartBranch(branchArg)
	if err != nil {
		return err
	}
	t, err := m.target(branch)
	if err != nil {
		return err
	}
	if err := m.SelfRepair(); err != nil {
		return err
	}

	hash, err := t.dir.Hash()
	if err != nil {
		return err
	}
	if hash == "" {
		return fmt.Errorf("there is no crannog for %s; start one with crannog checkout %s", branch, branch)
	}
	src, err := m.readSource(branch)
	if err != nil {
		return err
	}
	lock, err := m.lock(t)
	if err != nil {
		return err
	}
	defer lock.Unlock()

	if hash, err = t.dir.Hash(); err != nil {
		return err
	}
	current, err := m.store().Get(hash)
	if err != nil {
		return err
	}
	sessions, err := t.dir.sessions(true)
	if err != nil {
		return err
	}
	o, err := m.objects(t)
	if err != nil {
		return err
	}
	if !o.work {
		return errWorkVolumeMissing(t)
	}
	incomplete := m.noteMissing(t, o)
	c, next, err := m.review(t, src, current, sessions, false, incomplete)
	if err != nil {
		return err
	}
	switch c {
	case changeNone:
		m.UI.Done("The crannog is up to date")
	case changeReload:
		if err := m.reload(t, next); err != nil {
			return err
		}
	default:
		// A rebuilt proxy gets its secrets when it starts.
		return m.rebuild(t, next, o, false)
	}
	// A running proxy gets its secrets again, e.g. after crannog secret
	// set could not reach it (ADR 0033).
	return m.refreshSecrets(t)
}
