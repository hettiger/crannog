package cmd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/home"
	"github.com/hettiger/crannog/internal/repository"
	"github.com/hettiger/crannog/internal/slug"
	"github.com/hettiger/crannog/internal/testfs"
	"github.com/hettiger/crannog/internal/testgit"
)

func TestRefreshArgs(t *testing.T) {
	tests := []struct {
		args  []string
		valid bool
	}{
		{nil, true},
		{[]string{"feature/x"}, true},
		{[]string{"-a"}, true},
		{[]string{"--all"}, true},
		{[]string{"--all", "feature/x"}, false},
		{[]string{"a", "b"}, false},
	}
	for _, tt := range tests {
		c := &cobra.Command{Use: "refresh"}
		c.Flags().BoolP("all", "a", false, "")
		require.NoError(t, c.ParseFlags(tt.args))
		assert.Equal(t, tt.valid, refreshCmd.Args(c, c.Flags().Args()) == nil, tt.args)
	}
}

// The branch completes to the start branches, but not after --all, which
// takes none.
func TestRefreshCompletion(t *testing.T) {
	dir := testgit.Init(t)
	t.Chdir(dir)
	t.Setenv("HOME", t.TempDir())
	// The manager looks the container CLI up; completion never runs it.
	bin := t.TempDir()
	testgit.WriteFile(t, bin, "container", "#!/bin/sh\nexit 1\n", 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	repo, err := repository.Open(dir)
	require.NoError(t, err)
	// A crannog of main: its host directory with the start branch.
	h, err := home.OpenCrannogHome()
	require.NoError(t, err)
	testfs.WriteFile(t, h.Root, filepath.Join(home.CrannogPath(repo.ID, slug.BranchSlug("main")), "branch"), "main\n", 0o644)
	require.NoError(t, h.Close())
	t.Cleanup(func() {
		refreshAll = false
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
		rootCmd.SetArgs(nil)
	})

	run := func(words ...string) []string {
		var out bytes.Buffer
		rootCmd.SetOut(&out)
		rootCmd.SetErr(io.Discard)
		saved := os.Args
		os.Args = append([]string{"crannog", cobra.ShellCompRequestCmd, "refresh"}, words...)
		defer func() { os.Args = saved }()
		rootCmd.SetArgs(os.Args[1:])
		require.NoError(t, rootCmd.Execute())
		lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
		return lines[:len(lines)-1]
	}
	assert.Equal(t, []string{"main"}, run(""))
	assert.Equal(t, []string{}, run("-a", ""))
}
