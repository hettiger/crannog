package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/hettiger/crannog/internal/crannog"
)

func TestListTableShowsBranchStatusAndSessionsOnly(t *testing.T) {
	out := listTable([]crannog.Info{{
		Branch:   "main",
		Status:   "running",
		Sessions: 1,
		SSHHost:  "crannog-host-that-belongs-to-ssh-output",
	}}).String()

	assert.Contains(t, out, "BRANCH")
	assert.Contains(t, out, "STATUS")
	assert.Contains(t, out, "SESSIONS")
	assert.Contains(t, out, "main")
	assert.NotContains(t, out, "SSH HOST")
	assert.NotContains(t, out, "crannog-host-that-belongs-to-ssh-output")
}
