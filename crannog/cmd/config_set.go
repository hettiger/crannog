package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
)

var configSetCmd = &cobra.Command{
	Use:   "set <key> <value>",
	Short: "Set a key",
	Long: `Sets a key of the global configuration, after checking the value. A
value equal to the default is set too: it stays when a later version of
crannog changes the default. crannog config unset returns to the default.`,
	Example:           `  crannog config set network.pool 192.168.200.0/24`,
	Args:              cobra.ExactArgs(2),
	ValidArgsFunction: completeFirstArg(configKeys),
	RunE: func(cmd *cobra.Command, args []string) error {
		m, err := crannog.NewOutsideRepository(newUI(false))
		if err != nil {
			return err
		}
		return m.SetConfig(args[0], args[1])
	},
}

func init() {
	configCmd.AddCommand(configSetCmd)
}
