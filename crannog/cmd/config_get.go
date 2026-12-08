package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
)

var configGetCmd = &cobra.Command{
	Use:   "get <key>",
	Short: "Print the value of a key",
	Long: `Prints the value of a key of the global configuration, its default if
it is not set, and nothing else, e.g. for scripts.`,
	Example:           `  crannog config get network.pool`,
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: completeFirstArg(configKeys),
	RunE: func(cmd *cobra.Command, args []string) error {
		m, err := crannog.NewOutsideRepository(newUI(false))
		if err != nil {
			return err
		}
		value, err := m.ConfigValue(args[0])
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(cmd.OutOrStdout(), value)
		return err
	},
}

func init() {
	configCmd.AddCommand(configGetCmd)
}
