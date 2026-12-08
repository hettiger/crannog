package crannog

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/home"
	"github.com/hettiger/crannog/internal/testfs"
)

// writeGlobalConfig writes ~/.crannog/config.yml.
func (f *fixture) writeGlobalConfig(content string) {
	testfs.WriteFile(f.t, f.m.CrannogHome.Root, home.GlobalConfig, content, 0o644)
}

func (f *fixture) readGlobalConfig() string {
	data, err := f.m.CrannogHome.Root.ReadFile(home.GlobalConfig)
	require.NoError(f.t, err)
	return string(data)
}

func TestSetConfig(t *testing.T) {
	f := newFixture(t)
	require.NoError(t, f.m.SetConfig("network.pool", "192.168.200.0/24"))
	assert.Equal(t, "✓ network.pool is set to 192.168.200.0/24\nIt applies to networks created from now on; existing crannogs keep their subnets\n", f.out.String())
	assert.Equal(t, "network:\n  pool: 192.168.200.0/24\n", f.readGlobalConfig())
	pool, err := f.m.networkPool()
	require.NoError(t, err)
	assert.Equal(t, "192.168.200.0/24", pool.String())

	// The default is set too, so that it stays when the default changes.
	require.NoError(t, f.m.SetConfig("network.pool", "10.231.0.0/16"))
	assert.Equal(t, "network:\n  pool: 10.231.0.0/16\n", f.readGlobalConfig())
	settings, err := f.m.ConfigSettings()
	require.NoError(t, err)
	assert.False(t, settings[0].Default)
}

// set checks the key and the value before it writes anything.
func TestSetConfigRejects(t *testing.T) {
	f := newFixture(t)
	assert.EqualError(t, f.m.SetConfig("network.size", "28"), `"network.size" is no key of the global configuration; the keys are network.pool`)
	assert.EqualError(t, f.m.SetConfig("network.pool", "8.8.0.0/16"), `network.pool: "8.8.0.0/16" is not a private IPv4 range in CIDR notation without host bits, of at least a /29 (a prefix length of 29 or less, e.g. 10.231.0.0/16)`)
	assert.False(t, testfs.Exists(t, f.m.CrannogHome.Root, home.GlobalConfig))
}

// set and unset repair an invalid value, and keep the keys crannog does
// not know.
func TestSetConfigRepairsAnInvalidValue(t *testing.T) {
	f := newFixture(t)
	f.writeGlobalConfig("future: 1\nnetwork:\n  pool: 8.8.0.0/16\n")
	_, err := f.m.ConfigSettings()
	require.ErrorContains(t, err, "crannog config unset network.pool")
	_, err = f.m.ConfigValue("network.pool")
	require.ErrorContains(t, err, "crannog config unset network.pool")

	require.NoError(t, f.m.SetConfig("network.pool", "10.0.0.0/8"))
	assert.Equal(t, "future: 1\nnetwork:\n  pool: 10.0.0.0/8\n", f.readGlobalConfig())

	f.writeGlobalConfig("future: 1\nnetwork:\n  pool: 8.8.0.0/16\n")
	require.NoError(t, f.m.UnsetConfig("network.pool"))
	assert.Equal(t, "future: 1\n", f.readGlobalConfig())
}

// A file crannog cannot read stays as it is.
func TestSetConfigWithABrokenFile(t *testing.T) {
	f := newFixture(t)
	f.writeGlobalConfig("network: [\n")
	assert.ErrorContains(t, f.m.SetConfig("network.pool", "10.0.0.0/8"), "deleting it returns all settings to their defaults")
	assert.ErrorContains(t, f.m.UnsetConfig("network.pool"), "deleting it returns all settings to their defaults")
	assert.Equal(t, "network: [\n", f.readGlobalConfig())
}

func TestUnsetConfig(t *testing.T) {
	f := newFixture(t)
	require.NoError(t, f.m.UnsetConfig("network.pool"))
	assert.Equal(t, "network.pool is not set; the default 10.231.0.0/16 applies\n", f.out.String())
	assert.False(t, testfs.Exists(t, f.m.CrannogHome.Root, home.GlobalConfig), "nothing to write")

	f.writeGlobalConfig("network:\n  pool: 192.168.200.0/24\n")
	f.out.Reset()
	require.NoError(t, f.m.UnsetConfig("network.pool"))
	assert.Equal(t, "✓ network.pool is unset; the default 10.231.0.0/16 applies\n", f.out.String())
	assert.Empty(t, f.readGlobalConfig(), "the empty file stays")

	assert.ErrorContains(t, f.m.UnsetConfig("network"), `"network" is no key of the global configuration`)
}

func TestConfigSettingsAndValue(t *testing.T) {
	f := newFixture(t)
	settings, err := f.m.ConfigSettings()
	require.NoError(t, err)
	require.Len(t, settings, 1)
	assert.Equal(t, "network.pool", settings[0].Key.Name)
	assert.Equal(t, "10.231.0.0/16", settings[0].Value)
	assert.True(t, settings[0].Default)
	v, err := f.m.ConfigValue("network.pool")
	require.NoError(t, err)
	assert.Equal(t, "10.231.0.0/16", v)

	f.writeGlobalConfig("network:\n  pool: 192.168.200.0/24\n")
	settings, err = f.m.ConfigSettings()
	require.NoError(t, err)
	assert.Equal(t, "192.168.200.0/24", settings[0].Value)
	assert.False(t, settings[0].Default)
	v, err = f.m.ConfigValue("network.pool")
	require.NoError(t, err)
	assert.Equal(t, "192.168.200.0/24", v)

	_, err = f.m.ConfigValue("pool")
	assert.ErrorContains(t, err, `"pool" is no key`)
}

func TestConfigKeysSet(t *testing.T) {
	f := newFixture(t)
	keys, err := f.m.ConfigKeysSet()
	require.NoError(t, err)
	assert.Empty(t, keys)
	f.writeGlobalConfig("network:\n  pool: 192.168.200.0/24\n")
	keys, err = f.m.ConfigKeysSet()
	require.NoError(t, err)
	assert.Equal(t, []string{"network.pool"}, keys)
}
