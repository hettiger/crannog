package home

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/globalconfig"
	"github.com/hettiger/crannog/internal/testfs"
)

func openHome(t *testing.T) CrannogHome {
	t.Helper()
	h, err := OpenCrannogHome()
	require.NoError(t, err)
	t.Cleanup(func() { h.Close() })
	return h
}

func readGlobalConfig(t *testing.T, h CrannogHome) string {
	t.Helper()
	data, err := h.Root.ReadFile(GlobalConfig)
	require.NoError(t, err)
	return string(data)
}

// Opening the crannog home creates the global configuration with the
// defaults, and never changes an existing one.
func TestOpenCrannogHomeCreatesTheGlobalConfiguration(t *testing.T) {
	_, dir := testfs.TempRoot(t)
	t.Setenv("HOME", dir)

	h := openHome(t)
	assert.Equal(t, string(globalconfig.Template()), readGlobalConfig(t, h))

	testfs.WriteFile(t, h.Root, GlobalConfig, "network:\n  pool: 192.168.200.0/24\n", 0o644)
	h = openHome(t)
	assert.Equal(t, "network:\n  pool: 192.168.200.0/24\n", readGlobalConfig(t, h), "an edited file stays")

	require.NoError(t, h.Root.Remove(GlobalConfig))
	h = openHome(t)
	assert.Equal(t, string(globalconfig.Template()), readGlobalConfig(t, h), "a deleted file is created again")
}
