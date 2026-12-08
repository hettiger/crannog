package cmd

import (
	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/home"
	"github.com/hettiger/crannog/internal/preset"
	"github.com/hettiger/crannog/internal/ui"
)

var presetListCmd = &cobra.Command{
	Use:               "list",
	Short:             "List presets",
	Args:              cobra.NoArgs,
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		h, err := home.OpenCrannogHome()
		if err != nil {
			return err
		}
		list, err := preset.List(h)
		if err != nil {
			return err
		}
		t := ui.NewTable("NAME", "SOURCE", "PATH")
		for _, p := range list {
			t.Row(ui.Bold(p.Name), p.Source(), ui.Dim(p.Dir))
		}
		_, err = lipgloss.Fprintln(cmd.OutOrStdout(), t)
		return err
	},
}

func init() {
	presetCmd.AddCommand(presetListCmd)
}
