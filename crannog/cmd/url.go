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
}

// urlSchemes is the help of crannog url's subcommands, one per scheme.
var urlSchemes = map[crannog.Scheme]schemeHelp{
	crannog.HTTPS: {
		short: "Print https://<address> of the crannog",
		long: `Prints https://<address> of the running crannog of a branch, by default the
checked-out one: the crannog's address on its network, which the Mac
reaches. --port (-p) adds a port, --copy (-c) also copies the URL to the
clipboard. Nothing has to answer there.`,
		example: `  curl -s "$(crannog url https)/health"
  crannog url https -c -p 8443`,
	},
	crannog.HTTP: {
		short: "Print http://<address> of the crannog",
		long: `Prints http://<address> of the running crannog of a branch, by default the
checked-out one: the crannog's address on its network, which the Mac
reaches. --port (-p) adds a port, --copy (-c) also copies the URL to the
clipboard. Nothing has to answer there.`,
		example: `  curl -s "$(crannog url http -p 8080)/health"`,
	},
	crannog.Zed: {
		short: "Print Zed's URL of the repository in the crannog",
		long: `Prints zed://ssh/<host><path>, the URL that opens the repository in the
crannog of a branch, by default the checked-out one, in Zed. --copy (-c)
also copies it to the clipboard. The crannog need not run, and crannog
does not check that ssh reaches it.`,
		example: `  crannog url zed -c`,
	},
	crannog.MySQL: {
		short: "Print mysql://root@<address>:3306 of the crannog",
		long: `Prints mysql://root@<address>:3306 of the running crannog of a branch, by
default the checked-out one. --port (-p) changes the port, --copy (-c)
also copies the URL to the clipboard. Nothing has to answer there.`,
		example: `  crannog url mysql -c`,
	},
	crannog.Postgres: {
		short: "Print postgres://postgres@<address>:5432 of the crannog",
		long: `Prints postgres://postgres@<address>:5432 of the running crannog of a
branch, by default the checked-out one. --port (-p) changes the port,
--copy (-c) also copies the URL to the clipboard. Nothing has to answer
there.`,
		example: `  psql "$(crannog url postgres)/app"
  crannog url postgres -c`,
	},
}

func init() {
	addSchemeCommands(urlCmd, urlSchemes, func(cmd *cobra.Command, s crannog.Scheme, branch string, port uint16) error {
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
	for _, c := range urlCmd.Commands() {
		c.Flags().BoolP("copy", "c", false, "also copy the URL to the clipboard")
	}
	rootCmd.AddCommand(urlCmd)
}
