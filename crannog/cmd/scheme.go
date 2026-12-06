package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
)

// schemeHelp is the help of a scheme's subcommand of crannog open or
// crannog url.
type schemeHelp struct {
	short, long, example string
}

// newSchemeCommand returns the subcommand of scheme s, of crannog open or
// crannog url, with the help in help, and run as what it does. It takes a
// branch, completed to the start branches, and --port if s has a port.
func newSchemeCommand(s crannog.Scheme, help schemeHelp, run func(cmd *cobra.Command, s crannog.Scheme, branch string, port uint16) error) *cobra.Command {
	c := &cobra.Command{
		Use:               string(s) + " [branch]",
		Short:             help.short,
		Long:              help.long,
		Example:           help.example,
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
	return c
}

// noScheme is the Args of crannog open and crannog url: they fail for an
// unknown scheme instead of taking a default one, which would make a
// branch named like a scheme ambiguous (ADR 0027).
func noScheme(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	var names []string
	for _, s := range crannog.Schemes() {
		names = append(names, string(s))
	}
	return fmt.Errorf("unknown scheme %q for %q; the schemes are %s", args[0], cmd.CommandPath(), strings.Join(names, ", "))
}

// showHelp is the RunE of crannog open and crannog url without a scheme.
func showHelp(cmd *cobra.Command, _ []string) error { return cmd.Help() }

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
