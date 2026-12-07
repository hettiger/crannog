package crannog

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/google/renameio/v2"

	"github.com/hettiger/crannog/internal/globalconfig"
	"github.com/hettiger/crannog/internal/home"
	"github.com/hettiger/crannog/internal/ui"
)

// readGlobalConfig reads the file of the global configuration (ADR 0023).
// A missing one sets nothing; crannog config set creates it. It must be a
// regular file, never a symlink (ADR 0013).
func (m *Manager) readGlobalConfig() (*globalconfig.File, error) {
	file := m.CrannogHome.Abs(home.GlobalConfig)
	info, err := m.CrannogHome.Root.Lstat(home.GlobalConfig)
	if errors.Is(err, fs.ErrNotExist) {
		return globalconfig.Parse(nil)
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("the global configuration %s is not a regular file; deleting it returns all settings to their defaults", file)
	}
	data, err := m.CrannogHome.Root.ReadFile(home.GlobalConfig)
	if err != nil {
		return nil, err
	}
	f, err := globalconfig.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("cannot read the global configuration %s: %w; deleting it returns all settings to their defaults", file, err)
	}
	return f, nil
}

// writeGlobalConfig replaces the file of the global configuration.
func (m *Manager) writeGlobalConfig(f *globalconfig.File) error {
	data, err := f.Marshal()
	if err != nil {
		return err
	}
	return renameio.WriteFile(home.GlobalConfig, data, 0o644, renameio.WithRoot(m.CrannogHome.Root))
}

// globalConfig returns the global configuration in effect.
func (m *Manager) globalConfig() (*globalconfig.Config, error) {
	f, err := m.readGlobalConfig()
	if err != nil {
		return nil, err
	}
	c, err := f.Config()
	return c, withConfigHint(err)
}

// withConfigHint adds to an invalid value how to change it.
func withConfigHint(err error) error {
	var invalid *globalconfig.InvalidError
	if errors.As(err, &invalid) {
		name := invalid.Key.Name
		return fmt.Errorf("%w; change it with crannog config set %s <value>, or return to the default with crannog config unset %s", err, name, name)
	}
	return err
}

// ConfigSettings returns the values in effect of all keys of the global
// configuration (crannog config list).
func (m *Manager) ConfigSettings() ([]globalconfig.Setting, error) {
	f, err := m.readGlobalConfig()
	if err != nil {
		return nil, err
	}
	settings, err := f.Settings()
	return settings, withConfigHint(err)
}

// ConfigValue returns the value in effect of a key of the global
// configuration (crannog config get).
func (m *Manager) ConfigValue(name string) (string, error) {
	k, err := globalconfig.Lookup(name)
	if err != nil {
		return "", err
	}
	f, err := m.readGlobalConfig()
	if err != nil {
		return "", err
	}
	s, err := f.Setting(k)
	if err != nil {
		return "", withConfigHint(err)
	}
	return s.Value, nil
}

// SetConfig sets a key of the global configuration (crannog config set).
// A value equal to the default is set too: it stays when the default
// changes.
func (m *Manager) SetConfig(name, value string) error {
	k, err := globalconfig.Lookup(name)
	if err != nil {
		return err
	}
	value, err = k.Check(value)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	f, err := m.readGlobalConfig()
	if err != nil {
		return err
	}
	f.Set(k, value)
	if err := m.writeGlobalConfig(f); err != nil {
		return err
	}
	m.UI.Done("%s is set to %s", ui.Bold(name), value)
	m.UI.Info("%s", k.Note)
	return nil
}

// UnsetConfig unsets a key of the global configuration, so that it has
// its default (crannog config unset). A key that is not set is no error.
func (m *Manager) UnsetConfig(name string) error {
	k, err := globalconfig.Lookup(name)
	if err != nil {
		return err
	}
	f, err := m.readGlobalConfig()
	if err != nil {
		return err
	}
	if !f.Unset(k) {
		m.UI.Info("%s is not set; the default %s applies", ui.Bold(name), k.Default)
		return nil
	}
	if err := m.writeGlobalConfig(f); err != nil {
		return err
	}
	m.UI.Done("%s is unset; the default %s applies", ui.Bold(name), k.Default)
	return nil
}

// ConfigKeysSet returns the names of the keys the global configuration
// sets, for shell completion.
func (m *Manager) ConfigKeysSet() ([]string, error) {
	f, err := m.readGlobalConfig()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, k := range globalconfig.Keys {
		if f.IsSet(k) {
			names = append(names, k.Name)
		}
	}
	return names, nil
}
