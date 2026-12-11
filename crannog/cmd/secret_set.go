package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
)

var secretSetCmd = &cobra.Command{
	Use:   "set <name> [branch]",
	Short: "Set a secret",
	Long: `Sets a secret, by default globally: --repository (-r) sets it for the
current repository, --crannog (-c) for the crannog of a branch, by default
the checked-out one.

crannog asks for the value without showing it. From a pipe, it reads the
value from stdin, without one trailing newline. The running proxies that
use the secret get the new value. Environment variables a setup sets for
the secret (secret_env in config.yml) take effect with crannog apply.`,
	Example: `  crannog secret set github-token
  crannog secret set stripe-key -r
  crannog secret set github-token -c feature/x
  op read op://Private/GitHub/token | crannog secret set github-token`,
	Args:              secretArgs,
	ValidArgsFunction: completeSecretArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		u := newUI(false)
		m, err := crannog.NewOutsideRepository(u)
		if err != nil {
			return err
		}
		return m.SetSecret(args[0], secretKind(), secondArg(args), func() (string, error) {
			return u.AskSecret(args[0])
		})
	},
}

func init() {
	addSecretLevelFlags(secretSetCmd)
	secretSetCmd.MarkFlagsMutuallyExclusive("global", "repository", "crannog")
	secretCmd.AddCommand(secretSetCmd)
}
