package cmd

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
	"github.com/hettiger/crannog/internal/ui"
)

var secretListCmd = &cobra.Command{
	Use:   "list [name]",
	Short: "List secrets",
	Long: `Lists the secrets that apply here: global ones, those of the current
repository and those of the crannog of the checked-out branch, or with
--crannog (-c) of the crannog of a branch. For each, it shows the level the
crannog uses and the levels that level hides.

With a name, it lists where that secret is set, in all repositories and
crannogs, also those that no longer exist.`,
	Example: `  crannog secret list
  crannog secret list -c feature/x
  crannog secret list github-token`,
	Args: cobra.MaximumNArgs(1),
	ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if secretCrannog {
			return completeFirstArg(startBranches)(cmd, args, toComplete)
		}
		return completeFirstArg(secretNames)(cmd, args, toComplete)
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		m, err := crannog.NewOutsideRepository(newUI(false))
		if err != nil {
			return err
		}
		if len(args) == 1 && !secretCrannog {
			return listSecretPlaces(cmd, m, args[0])
		}
		uses, orphaned, err := m.Secrets(firstArg(args), secretCrannog)
		if err != nil {
			return err
		}
		if len(uses) == 0 {
			messages(cmd).Info("No secrets apply here. Set one with %s", ui.Command("crannog secret set"))
		} else {
			t := ui.NewTable("NAME", "USED", "ALSO SET")
			for _, u := range uses {
				also := make([]string, 0, len(u.Also))
				for _, k := range u.Also {
					also = append(also, k.String())
				}
				t.Row(ui.Bold(u.Name), u.Used.String(), ui.Dim(strings.Join(also, ", ")))
			}
			if _, err := lipgloss.Fprintln(cmd.OutOrStdout(), t); err != nil {
				return err
			}
		}
		if len(orphaned) > 0 {
			messages(cmd).Info("Also kept for repositories or crannogs that no longer exist: %s; %s shows where",
				strings.Join(orphaned, ", "), ui.Command("crannog secret list <name>"))
		}
		return nil
	},
}

func listSecretPlaces(cmd *cobra.Command, m *crannog.Manager, name string) error {
	places, err := m.SecretPlaces(name)
	if err != nil {
		return err
	}
	t := ui.NewTable("WHERE", "LEVEL")
	for _, p := range places {
		level := p.Kind.String()
		if p.Missing {
			level += " (not found)"
		}
		where := p.Where
		if where == "" {
			where = "everywhere"
		}
		t.Row(where, level)
	}
	_, err = lipgloss.Fprintln(cmd.OutOrStdout(), t)
	return err
}

func init() {
	secretListCmd.Flags().BoolVarP(&secretCrannog, "crannog", "c", false, "the crannog of a branch instead of the checked-out one")
	secretCmd.AddCommand(secretListCmd)
}
