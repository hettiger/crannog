package cmd

import (
	"fmt"
	"strings"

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
}

// openSchemes is the help of crannog open's subcommands, one per scheme.
var openSchemes = map[crannog.Scheme]schemeHelp{
	crannog.HTTPS: {
		short: "Open https://<address> of the crannog in the browser",
		long: `Opens https://<address> of the running crannog of a branch, by default the
checked-out one, in the browser: the crannog's address on its network,
which the Mac reaches. --port (-p) adds a port. crannog checks first that
something accepts connections on the port, 443 by default, and fails
otherwise; which server answers is up to the crannog's setup.`,
		example: `  crannog open https
  crannog open https feature/x -p 8443`,
	},
	crannog.HTTP: {
		short: "Open http://<address> of the crannog in the browser",
		long: `Opens http://<address> of the running crannog of a branch, by default the
checked-out one, in the browser: the crannog's address on its network,
which the Mac reaches. --port (-p) adds a port. crannog checks first that
something accepts connections on the port, 80 by default, and fails
otherwise; which server answers is up to the crannog's setup.`,
		example: `  crannog open http
  crannog open http -p 8080`,
	},
	crannog.Zed: {
		short: "Open the repository in the crannog in Zed",
		long: `Opens the repository in the running crannog of a branch, by default the
checked-out one, in Zed, as a remote project over SSH
(zed://ssh/<host><path>). crannog checks first, as crannog ssh does, that
ssh reaches the crannog, which needs this line at the top of
~/.ssh/config:

  Include ~/.crannog/ssh/config`,
		example: `  crannog open zed
  crannog open zed feature/x`,
	},
	crannog.MySQL: {
		short: "Open the crannog's MySQL server in a database client",
		long: `Opens mysql://root@<address>:3306 of the running crannog of a branch, by
default the checked-out one, in the database client macOS hands such URLs
to. --port (-p) changes the port. crannog checks first that something
accepts connections there. The setup must run the server on all
addresses, with root connecting from any address without a password.`,
		example: `  crannog open mysql
  crannog open mysql feature/x -p 3307`,
	},
	crannog.Postgres: {
		short: "Open the crannog's PostgreSQL server in a database client",
		long: `Opens postgres://postgres@<address>:5432 of the running crannog of a
branch, by default the checked-out one, in the database client macOS hands
such URLs to. --port (-p) changes the port. crannog checks first that
something accepts connections there. The setup must run the server on all
addresses, with postgres connecting from any address without a password.`,
		example: `  crannog open postgres
  crannog open postgres feature/x -p 5433`,
	},
}

func init() {
	addSchemeCommands(openCmd, openSchemes, func(cmd *cobra.Command, s crannog.Scheme, branch string, port uint16) error {
		m, err := crannog.New(newUI(false))
		if err != nil {
			return err
		}
		return m.Open(branch, s, port)
	})
	rootCmd.AddCommand(openCmd)
}

// schemeHelp is the help of a scheme's subcommand.
type schemeHelp struct {
	short, long, example string
}

// addSchemeCommands adds a subcommand per scheme to parent, crannog open
// or crannog url, with the help in help, and run as what it does. parent
// shows its help without a scheme and fails for an unknown one: a default
// scheme would make a branch named like a scheme ambiguous (ADR 0027).
// Each subcommand takes a branch, completed to the start branches, and
// --port if its scheme has a port.
func addSchemeCommands(parent *cobra.Command, help map[crannog.Scheme]schemeHelp, run func(cmd *cobra.Command, s crannog.Scheme, branch string, port uint16) error) {
	var names []string
	for _, s := range crannog.Schemes() {
		names = append(names, string(s))
		h, ok := help[s]
		if !ok {
			panic(fmt.Sprintf("no help for %s %s", parent.Name(), s))
		}
		c := &cobra.Command{
			Use:               string(s) + " [branch]",
			Short:             h.short,
			Long:              h.long,
			Example:           h.example,
			Args:              cobra.MaximumNArgs(1),
			ValidArgsFunction: completeFirstArg(startBranches),
			RunE: func(cmd *cobra.Command, args []string) error {
				port, err := portFlag(cmd)
				if err != nil {
					return err
				}
				return run(cmd, s, firstArg(args), port)
			},
		}
		if s.HasPort() {
			c.Flags().IntP("port", "p", 0, fmt.Sprintf("the port of the server in the crannog (default %d)", s.DefaultPort()))
		}
		parent.AddCommand(c)
	}
	parent.Args = func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			return fmt.Errorf("unknown scheme %q for %q; the schemes are %s", args[0], cmd.CommandPath(), strings.Join(names, ", "))
		}
		return nil
	}
	parent.ValidArgsFunction = cobra.NoFileCompletions
	parent.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
}

// portFlag returns the value of --port, 0 if it is not given or the
// command has none.
func portFlag(cmd *cobra.Command) (uint16, error) {
	f := cmd.Flags().Lookup("port")
	if f == nil || !f.Changed {
		return 0, nil
	}
	port, err := cmd.Flags().GetInt("port")
	if err != nil {
		return 0, err
	}
	if port < 1 || port > 65535 {
		return 0, fmt.Errorf("--port must be between 1 and 65535, not %d", port)
	}
	return uint16(port), nil
}
