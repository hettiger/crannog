package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
	"github.com/hettiger/crannog/internal/pbcopy"
)

var urlCmd = &cobra.Command{
	Use:   "url",
	Short: "Print the URL crannog open opens, for scripts",
	Long: `Prints the URL that crannog open opens for the crannog of a branch, by
default the checked-out one, to stdout, for pipes and subshells. The
scheme of the URL is the command, as for crannog open. --copy (-c) also
copies the URL to the clipboard.

crannog url checks only what the URL is built from: https, http, mysql
and postgres need the crannog to run, for its address, but nothing has to
answer there; zed needs only the crannog, running or not, and not your
SSH config. It never starts a crannog.`,
	Example: `  curl -s "$(crannog url https)/health"
  crannog url postgres -c
  crannog url zed feature/x`,
	Args:              noScheme,
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE:              showHelp,
}

func init() {
	rootCmd.AddCommand(urlCmd)
}

// newURLCommand returns the subcommand of crannog url for scheme s, with
// --copy.
func newURLCommand(s crannog.Scheme, help schemeHelp) *cobra.Command {
	c := newSchemeCommand(s, help, func(cmd *cobra.Command, s crannog.Scheme, branch string, port uint16) error {
		m, err := crannog.New(newUI(false))
		if err != nil {
			return err
		}
		u, err := m.URL(branch, s, port)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintln(cmd.OutOrStdout(), u); err != nil {
			return err
		}
		toClipboard, err := cmd.Flags().GetBool("copy")
		if err != nil || !toClipboard {
			return err
		}
		return pbcopy.Copy(u)
	})
	c.Flags().BoolP("copy", "c", false, "also copy the URL to the clipboard")
	return c
}
