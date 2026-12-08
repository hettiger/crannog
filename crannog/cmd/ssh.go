package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
	"github.com/hettiger/crannog/internal/pbcopy"
)

var (
	sshHost     bool
	sshPath     bool
	sshHostPath bool
	sshCopy     bool
)

var sshCmd = &cobra.Command{
	Use:   "ssh [branch]",
	Short: "Open an SSH shell in the crannog of a branch",
	Long: `Connects with ssh to the crannog of a branch, by default the checked-out
one, and opens the agent's login shell in the repository, or runs the
command after -- there, like a session.

The crannog must be running, e.g. after crannog checkout -d: crannog ssh
never starts it. ssh must use crannog's Host blocks; add this line once at
the top of ~/.ssh/config:

  Include ~/.crannog/ssh/config

An SSH connection is not a session: it does not keep the crannog running
and ends when the crannog stops. ssh's exit code becomes crannog's exit
code.

--host (-H) prints the crannog's SSH host instead, for other tools, and
--path (-p) the path of the repository in the crannog. Both, --hostpath
or -Hp print <host>:<path>, as scp, rsync and sftp take it. --copy (-c)
also copies what is printed to the clipboard, e.g. -cHp. The crannog need not run for
them.`,
	Example: `  crannog ssh
  crannog ssh feature/x
  crannog ssh -- git status
  crannog ssh feature/x -- npm test
  crannog ssh -cHp
  scp notes.txt "$(crannog ssh -Hp)/"`,
	Args:              branchAndCommandArgs,
	ValidArgsFunction: completeFirstArg(startBranches),
	RunE: func(cmd *cobra.Command, args []string) error {
		branch, command := splitBranchAndCommand(cmd, args)
		printing := sshHost || sshPath || sshHostPath
		if err := checkSSHFlags(printing, sshCopy, command); err != nil {
			return err
		}
		m, err := crannog.New(newUI(false))
		if err != nil {
			return err
		}
		if !printing {
			return m.SSH(branch, command)
		}
		host, dir, err := m.SSHAddress(branch)
		if err != nil {
			return err
		}
		s := sshAddress(host, dir, sshHost || sshHostPath, sshPath || sshHostPath)
		if _, err := fmt.Fprintln(cmd.OutOrStdout(), s); err != nil {
			return err
		}
		if sshCopy {
			return pbcopy.Copy(s)
		}
		return nil
	},
}

// checkSSHFlags fails for flags of crannog ssh that do not go together:
// printing takes no command, and --copy needs something printed.
func checkSSHFlags(printing, toClipboard bool, command []string) error {
	if printing && len(command) > 0 {
		return errors.New("--host, --path and --hostpath take no command after --")
	}
	if toClipboard && !printing {
		return errors.New("--copy needs --host, --path or --hostpath")
	}
	return nil
}

// sshAddress returns what crannog ssh prints: the host, the path, or
// both as <host>:<path>.
func sshAddress(host, dir string, withHost, withPath bool) string {
	switch {
	case withHost && withPath:
		return host + ":" + dir
	case withHost:
		return host
	default:
		return dir
	}
}

func init() {
	sshCmd.Flags().BoolVarP(&sshHost, "host", "H", false, "print the crannog's SSH host")
	sshCmd.Flags().BoolVarP(&sshPath, "path", "p", false, "print the path of the repository in the crannog")
	sshCmd.Flags().BoolVar(&sshHostPath, "hostpath", false, "print <host>:<path>, like -Hp")
	sshCmd.Flags().BoolVarP(&sshCopy, "copy", "c", false, "also copy what --host, --path or --hostpath print to the clipboard")
	rootCmd.AddCommand(sshCmd)
}
