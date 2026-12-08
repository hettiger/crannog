package cmd

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/globalconfig"
	"github.com/hettiger/crannog/internal/home"
	"github.com/hettiger/crannog/internal/testfs"
	"github.com/hettiger/crannog/internal/testgit"
)

func TestConfigArgs(t *testing.T) {
	assert.ErrorContains(t, execute(t, "config", "get"), "accepts 1 arg(s)")
	assert.ErrorContains(t, execute(t, "config", "set", "network.pool"), "accepts 2 arg(s)")
	assert.ErrorContains(t, execute(t, "config", "unset"), "accepts 1 arg(s)")
	assert.ErrorContains(t, execute(t, "config", "list", "x"), "unknown command")
}

// Defaults are marked.
func TestConfigTable(t *testing.T) {
	var out bytes.Buffer
	_, err := lipgloss.Fprintln(&out, configTable([]globalconfig.Setting{
		{Key: globalconfig.NetworkPool, Value: "10.231.0.0/16", Default: true},
		{Key: globalconfig.Key{Name: "x.y"}, Value: "1"},
	}))
	require.NoError(t, err)
	assert.Equal(t, "KEY           VALUE\nnetwork.pool  10.231.0.0/16 (default)\nx.y           1\n", out.String())
}

func TestConfigHelpListsTheKeys(t *testing.T) {
	assert.Contains(t, configCmd.Long, "  network.pool\n      Private IPv4 range the crannogs' networks get a /29 each from (default: 10.231.0.0/16)")
}

// get and set complete the keys, unset the keys set.
func TestConfigCompletion(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	// The manager looks the container CLI up; completion never runs it.
	bin := t.TempDir()
	testgit.WriteFile(t, bin, "container", "#!/bin/sh\nexit 1\n", 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Cleanup(func() {
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
		rootCmd.SetArgs(nil)
	})

	run := func(words ...string) []string {
		var out bytes.Buffer
		rootCmd.SetOut(&out)
		rootCmd.SetErr(io.Discard)
		saved := os.Args
		os.Args = append([]string{"crannog", cobra.ShellCompRequestCmd, "config"}, words...)
		defer func() { os.Args = saved }()
		rootCmd.SetArgs(os.Args[1:])
		require.NoError(t, rootCmd.Execute())
		lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
		return lines[:len(lines)-1]
	}
	assert.Equal(t, []string{"network.pool"}, run("get", ""))
	assert.Equal(t, []string{"network.pool"}, run("set", "n"))
	assert.Equal(t, []string{}, run("set", "network.pool", ""), "no values")
	assert.Equal(t, []string{}, run("unset", ""), "nothing set")

	h, err := home.OpenCrannogHome()
	require.NoError(t, err)
	testfs.WriteFile(t, h.Root, home.GlobalConfig, "network:\n  pool: 10.0.0.0/8\n", 0o644)
	require.NoError(t, h.Close())
	assert.Equal(t, []string{"network.pool"}, run("unset", ""))
	assert.Equal(t, []string{}, run("unset", "network.pool", ""))
}
