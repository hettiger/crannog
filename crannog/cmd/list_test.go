package cmd

import (
	"bytes"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/stretchr/testify/assert"

	"github.com/hettiger/crannog/internal/crannog"
)

// The table shows start branch, status and sessions, with – for none.
func TestListTable(t *testing.T) {
	var out bytes.Buffer
	_, err := lipgloss.Fprintln(&out, listTable([]crannog.Info{
		{Branch: "feature/x", Status: "stopped"},
		{Branch: "main", Status: "running", Sessions: 2},
	}))
	assert.NoError(t, err)
	assert.Equal(t, "BRANCH     STATUS     SESSIONS\nfeature/x  ○ stopped  –\nmain       ● running  2\n", out.String())
}
