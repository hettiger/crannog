package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
)

var pushCmd = &cobra.Command{
	Use:   "push [branch]",
	Short: "Merge and push branch",
	Long: `Does what crannog merge does, then pushes the branch to the branch of the
same name on its remote. It never pushes with force.

crannog push picks the remote like git push does:

  1. the branch's push remote, e.g. your fork
     (branch.<branch>.pushRemote or remote.pushDefault)
  2. otherwise the remote of the branch's upstream
     (git branch --set-upstream-to)

Without either, it stops before anything changes.

When it pushes to the upstream's remote, the upstream must have the same
name as the branch. A branch created from origin/main, for example, would
otherwise land on main, so crannog push stops. Push such a branch with git
itself.

crannog push uses your git configuration, ssh keys and saved credentials,
but runs in a sandbox that cannot save anything new. If you push to a host
for the first time, run git push yourself once: it saves the host key and
your credentials, and crannog push uses them from then on.`,
	Example: `  crannog push
  crannog push feature/x`,
	Args:              cobra.MaximumNArgs(1),
	ValidArgsFunction: completeFirstArg(startBranches),
	RunE: func(cmd *cobra.Command, args []string) error {
		m, err := crannog.New(newUI(false))
		if err != nil {
			return err
		}
		return m.Push(firstArg(args))
	},
}

func init() {
	rootCmd.AddCommand(pushCmd)
}
