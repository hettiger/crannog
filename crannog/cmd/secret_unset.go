package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
	"github.com/hettiger/crannog/internal/secret"
)

var secretUnsetCmd = &cobra.Command{
	Use:   "unset <name> [branch]",
	Short: "Unset a secret",
	Long: `Unsets a secret, by default everywhere here (--all, -a): globally, in
the current repository and in the crannog of a branch, by default the
checked-out one. --global (-g), --repository (-r) and --crannog (-c)
unset it on one level only. Other repositories and crannogs keep theirs.

The running proxies that used it get the less specific level instead, if
there is one. Environment variables a setup sets for the secret
(secret_env in config.yml) take effect with crannog apply.`,
	Example: `  crannog secret unset github-token
  crannog secret unset github-token -r
  crannog secret unset github-token -c feature/x`,
	Args:              secretArgs,
	ValidArgsFunction: completeSecretArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		m, err := crannog.NewOutsideRepository(newUI(false))
		if err != nil {
			return err
		}
		var kinds []secret.Kind
		if secretGlobal || secretRepository || secretCrannog {
			kinds = []secret.Kind{secretKind()}
		}
		return m.UnsetSecret(args[0], kinds, secondArg(args))
	},
}

func init() {
	addSecretLevelFlags(secretUnsetCmd)
	secretUnsetCmd.Flags().BoolVarP(&secretAll, "all", "a", false, "globally, in the current repository and in the crannog of a branch (the default)")
	secretUnsetCmd.MarkFlagsMutuallyExclusive("global", "repository", "crannog", "all")
	secretCmd.AddCommand(secretUnsetCmd)
}
