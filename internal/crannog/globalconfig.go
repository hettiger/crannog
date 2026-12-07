package crannog

import (
	"fmt"

	"github.com/hettiger/crannog/internal/globalconfig"
	"github.com/hettiger/crannog/internal/home"
	"github.com/hettiger/crannog/internal/hostfs"
)

// globalConfig reads the global configuration, creating it with the
// defaults if it is missing; an existing one is never changed. It must be
// a regular file, never a symlink (ADR 0013).
func (m *Manager) globalConfig() (*globalconfig.Config, error) {
	file := m.CrannogHome.Abs(home.GlobalConfig)
	if _, err := hostfs.CreateFile(m.CrannogHome.Root, home.GlobalConfig, globalconfig.Template(), 0o644); err != nil {
		return nil, fmt.Errorf("creating %s: %w", file, err)
	}
	info, err := m.CrannogHome.Root.Lstat(home.GlobalConfig)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", file)
	}
	data, err := m.CrannogHome.Root.ReadFile(home.GlobalConfig)
	if err != nil {
		return nil, err
	}
	c, err := globalconfig.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return c, nil
}
