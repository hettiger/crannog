package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
)

var configUnsetCmd = &cobra.Command{
	Use:   "unset <key>",
	Short: "Unset a key, so that it has its default",
	Long: `Unsets a key of the global configuration, so that it has its default. A
key that is not set is no error.`,
	Example:           `  crannog config unset network.pool`,
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: completeFirstArg(configKeysSet),
	RunE: func(cmd *cobra.Command, args []string) error {
		m, err := crannog.NewOutsideRepository(newUI(false))
		if err != nil {
			return err
		}
		return m.UnsetConfig(args[0])
	},
}

func init() {
	configCmd.AddCommand(configUnsetCmd)
}
