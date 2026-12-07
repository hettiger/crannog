package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/secret"
)

var (
	secretGlobal     bool
	secretRepository bool
	secretCrannog    bool
	secretAll        bool
)

var secretCmd = &cobra.Command{
	Use:   "secret",
	Short: "Set, unset and list the secrets the proxy adds to requests",
	Long: `Manages the secrets the proxy of a crannog adds to requests, e.g. a token
for an API: the agent only sees a placeholder. A secret is set globally, for
a repository or for a crannog; a crannog uses the most specific one. Its
setup's iron-proxy.yaml names it by its name, as /run/secrets/<name>.

crannog keeps secrets in its own keychain,
~/.crannog/secrets/crannog-secrets.keychain-db, and gives each running proxy
its secrets in memory, never on disk.`,
}

// addSecretLevelFlags adds --global, --repository and --crannog to set and
// unset.
func addSecretLevelFlags(c *cobra.Command) {
	c.Flags().BoolVarP(&secretGlobal, "global", "g", false, "the global level")
	c.Flags().BoolVarP(&secretRepository, "repository", "r", false, "the level of the current repository")
	c.Flags().BoolVarP(&secretCrannog, "crannog", "c", false, "the level of the crannog of a branch, by default the checked-out one")
}

// secretArgs checks the arguments of set and unset: a name, and a
// branch only for --crannog or, for unset, --all, its default.
func secretArgs(cmd *cobra.Command, args []string) error {
	if err := cobra.RangeArgs(1, 2)(cmd, args); err != nil {
		return err
	}
	if len(args) == 2 && !takesBranch(cmd) {
		if cmd.Name() == "unset" {
			return errors.New("a branch needs --all (-a) or --crannog (-c)")
		}
		return errors.New("a branch needs --crannog (-c)")
	}
	return nil
}

// takesBranch reports whether the level of set or unset takes a branch:
// --crannog, and for unset --all, also when it is not given.
func takesBranch(cmd *cobra.Command) bool {
	if cmd.Name() == "unset" {
		return !secretGlobal && !secretRepository
	}
	return secretCrannog
}

// completeSecretArgs completes the name, then the branch of --crannog or
// --all.
func completeSecretArgs(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	if len(args) == 0 {
		return completeFirstArg(secretNames)(cmd, args, toComplete)
	}
	if len(args) == 1 && takesBranch(cmd) {
		return completeFirstArg(startBranches)(cmd, nil, toComplete)
	}
	return nil, cobra.ShellCompDirectiveNoFileComp
}

// secretKind returns the level of --global, --repository or --crannog;
// global without one.
func secretKind() secret.Kind {
	switch {
	case secretRepository:
		return secret.Repository
	case secretCrannog:
		return secret.Crannog
	default:
		return secret.Global
	}
}

func init() {
	rootCmd.AddCommand(secretCmd)
}
