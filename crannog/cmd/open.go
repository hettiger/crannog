package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
)

var openCmd = &cobra.Command{
	Use:   "open",
	Short: "Open the running crannog of a branch in the browser, Zed or a database client",
	Long: `Opens a URL of the running crannog of a branch, by default the checked-out
one, in its app on your Mac. The scheme of the URL is the command: https
and http open a server in the crannog in the browser, zed the repository
in Zed, mysql and postgres a database server in a database client.

crannog checks first that something accepts connections on the port, or
for zed that ssh reaches the crannog, and fails otherwise. It never
starts a crannog; start it e.g. with crannog checkout -d.

crannog url prints the URL instead, for scripts.`,
	Example: `  crannog open https
  crannog open http -p 8080
  crannog open zed feature/x
  crannog open postgres feature/x`,
	Args:              noScheme,
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE:              showHelp,
}

func init() {
	rootCmd.AddCommand(openCmd)
}

// newOpenCommand returns the subcommand of crannog open for scheme s.
func newOpenCommand(s crannog.Scheme, help schemeHelp) *cobra.Command {
	return newSchemeCommand(s, help, func(_ *cobra.Command, s crannog.Scheme, branch string, port uint16) error {
		m, err := crannog.New(newUI(false))
		if err != nil {
			return err
		}
		return m.Open(branch, s, port)
	})
}
