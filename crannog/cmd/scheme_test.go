package cmd

import (
	"bytes"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/crannog"
)

// open and url have a subcommand per scheme, in the order of
// crannog.Schemes. Schemes with a port take -p, url's subcommands -c.
func TestSchemeCommands(t *testing.T) {
	for _, parent := range []*cobra.Command{openCmd, urlCmd} {
		var names []string
		for _, s := range crannog.Schemes() {
			c, args, err := parent.Find([]string{string(s)})
			require.NoError(t, err, s)
			require.Empty(t, args)
			names = append(names, c.Name())
			assert.Equal(t, s.HasPort(), c.Flags().Lookup("port") != nil, "%s %s --port", parent.Name(), s)
			assert.Equal(t, parent == urlCmd, c.Flags().Lookup("copy") != nil, "%s %s --copy", parent.Name(), s)
		}
		assert.Equal(t, []string{"https", "http", "zed", "mysql", "postgres"}, names)
		assert.Len(t, parent.Commands(), len(names), "no other subcommands")
	}
	assert.False(t, crannog.Zed.HasPort())
}

// Without a scheme, open and url show their help; an unknown scheme, an
// invalid port and -p for zed fail before anything runs.
func TestSchemeArgs(t *testing.T) {
	for _, name := range []string{"open", "url"} {
		var out bytes.Buffer
		resetFlags()
		t.Cleanup(resetFlags)
		rootCmd.SetOut(&out)
		rootCmd.SetArgs([]string{name})
		require.NoError(t, rootCmd.Execute(), name)
		assert.Contains(t, out.String(), "crannog "+name+" [command]")
		assert.Contains(t, out.String(), "postgres")
	}

	tests := []struct {
		args []string
		want string
	}{
		{[]string{"open", "main"}, `unknown scheme "main" for "crannog open"; the schemes are https, http, zed, mysql, postgres`},
		{[]string{"url", "ftp"}, `unknown scheme "ftp" for "crannog url"; the schemes are https, http, zed, mysql, postgres`},
		{[]string{"open", "https", "a", "b"}, "accepts at most 1 arg(s), received 2"},
		{[]string{"open", "https", "--port=0"}, "--port must be between 1 and 65535, not 0"},
		{[]string{"open", "http", "-p", "65536"}, "--port must be between 1 and 65535, not 65536"},
		{[]string{"open", "mysql", "-p", "-1"}, "--port must be between 1 and 65535, not -1"},
		{[]string{"url", "postgres", "--port", "0"}, "--port must be between 1 and 65535, not 0"},
		{[]string{"open", "zed", "-p", "8080"}, "unknown shorthand flag: 'p' in -p"},
		{[]string{"url", "zed", "--port", "8080"}, "unknown flag: --port"},
		{[]string{"open", "https", "-c"}, "unknown shorthand flag: 'c' in -c"},
		{[]string{"open", "--zed"}, "unknown flag: --zed"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			assert.EqualError(t, execute(t, tt.args...), tt.want)
		})
	}
}

// -cp 8080 sets --copy and --port of url.
func TestURLShorthands(t *testing.T) {
	t.Cleanup(resetFlags)
	c, _, err := urlCmd.Find([]string{"https"})
	require.NoError(t, err)
	require.NoError(t, c.ParseFlags([]string{"-cp", "8080"}))
	toClipboard, err := c.Flags().GetBool("copy")
	require.NoError(t, err)
	assert.True(t, toClipboard)
	port, err := portFlag(c)
	require.NoError(t, err)
	assert.Equal(t, uint16(8080), port)
}
