package cmd

import (
	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
	"github.com/hettiger/crannog/internal/globalconfig"
	"github.com/hettiger/crannog/internal/ui"
)

var configListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all keys with their values",
	Long: `Lists all keys of the global configuration with their values. A key that
is not set has its default, marked (default).`,
	Args:              cobra.NoArgs,
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		m, err := crannog.NewOutsideRepository(newUI(false))
		if err != nil {
			return err
		}
		settings, err := m.ConfigSettings()
		if err != nil {
			return err
		}
		_, err = lipgloss.Fprintln(cmd.OutOrStdout(), configTable(settings))
		return err
	},
}

func configTable(settings []globalconfig.Setting) *ui.Table {
	t := ui.NewTable("KEY", "VALUE")
	for _, s := range settings {
		value := s.Value
		if s.Default {
			value += " " + ui.Dim("(default)")
		}
		t.Row(ui.Bold(s.Key.Name), value)
	}
	return t
}

func init() {
	configCmd.AddCommand(configListCmd)
}
