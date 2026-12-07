package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
	"github.com/hettiger/crannog/internal/globalconfig"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "List, get, set and unset the global configuration",
	Long: `Manages the global configuration: settings of this Mac for all
repositories. A key that is not set has its default.

Keys:
` + configKeysHelp(),
}

// configKeysHelp lists the keys with what they set and their defaults.
func configKeysHelp() string {
	var b strings.Builder
	for _, k := range globalconfig.Keys {
		fmt.Fprintf(&b, "  %s\n      %s (default: %s)\n", k.Name, k.Summary, k.Default)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// configKeys lists the keys of the global configuration, for shell
// completion.
func configKeys() ([]string, error) { return globalconfig.Names(), nil }

// configKeysSet lists the keys the global configuration sets, for shell
// completion of unset.
func configKeysSet() ([]string, error) {
	m, err := crannog.NewOutsideRepository(newUI(false))
	if err != nil {
		return nil, err
	}
	return m.ConfigKeysSet()
}

func init() {
	rootCmd.AddCommand(configCmd)
}
