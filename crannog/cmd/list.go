package cmd

import (
	"strconv"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
	"github.com/hettiger/crannog/internal/ui"
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List the crannogs of this repository",
	Long: `Lists the crannogs of the current repository: start branch, status
and running sessions.`,
	Args:              cobra.NoArgs,
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		m, err := crannog.New(newUI(false))
		if err != nil {
			return err
		}
		list, err := m.List()
		if err != nil {
			return err
		}
		if len(list) == 0 {
			messages(cmd).Info("No crannogs in this repository. Start one with %s", ui.Command("crannog checkout"))
			return nil
		}
		_, err = lipgloss.Fprintln(cmd.OutOrStdout(), listTable(list))
		return err
	},
}

func listTable(list []crannog.Info) *ui.Table {
	t := ui.NewTable("BRANCH", "STATUS", "SESSIONS")
	for _, c := range list {
		sessions := ui.None()
		if c.Sessions > 0 {
			sessions = strconv.Itoa(c.Sessions)
		}
		t.Row(ui.Branch(c.Branch), ui.Status(c.Status), sessions)
	}
	return t
}

func init() {
	rootCmd.AddCommand(listCmd)
}
