package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
)

var mergeCmd = &cobra.Command{
	Use:   "merge [branch]",
	Short: "Fast-forward branch to its crannog",
	Long: `Fetches the branches of the running crannog of a branch, by default the
checked-out one, and fast-forwards the branch to the crannog's branch of
the same name. It never creates a merge commit: if the branches have
diverged, nothing changes.

If the branch is checked out in the current worktree, git merge --ff-only
also updates its files; otherwise only the branch moves. For a branch
checked out in another worktree, run crannog merge in that worktree.`,
	Example: `  crannog merge
  crannog merge feature/x`,
	Args:              cobra.MaximumNArgs(1),
	ValidArgsFunction: completeFirstArg(startBranches),
	RunE: func(cmd *cobra.Command, args []string) error {
		m, err := crannog.New(newUI(false))
		if err != nil {
			return err
		}
		return m.Merge(firstArg(args))
	},
}

func init() {
	rootCmd.AddCommand(mergeCmd)
}
