package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
)

var refreshAll bool

var refreshCmd = &cobra.Command{
	Use:   "refresh [branch]",
	Short: "Bring your branches into a running crannog",
	Long: `Brings the state of your repository into the running crannog of a branch,
by default the checked-out one, while its sessions go on. For the agent, it
is what git fetch origin would be:

  - your local branches arrive as origin/*, and the origin/* of branches
    you deleted go away
  - your tags arrive, also over the crannog's tags of the same name; its
    tags of other names stay

The crannog's own branches stay as they are, the branch it started from
included.

A stopped crannog is not started: crannog checkout refreshes a crannog
when no session runs in it. With --all (-a), crannog refresh refreshes
every running crannog of the repository.`,
	Example: `  crannog refresh
  crannog refresh feature/x
  crannog refresh --all`,
	Args: func(cmd *cobra.Command, args []string) error {
		if all, _ := cmd.Flags().GetBool("all"); all && len(args) > 0 {
			return errors.New("--all takes no branch")
		}
		return cobra.MaximumNArgs(1)(cmd, args)
	},
	ValidArgsFunction: completeFirstArg(startBranches),
	RunE: func(cmd *cobra.Command, args []string) error {
		m, err := crannog.New(newUI(false))
		if err != nil {
			return err
		}
		if refreshAll {
			return m.RefreshAll()
		}
		return m.Refresh(firstArg(args))
	},
}

func init() {
	refreshCmd.Flags().BoolVarP(&refreshAll, "all", "a", false, "refresh every running crannog of the repository")
	rootCmd.AddCommand(refreshCmd)
}
