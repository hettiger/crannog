package cmd

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
