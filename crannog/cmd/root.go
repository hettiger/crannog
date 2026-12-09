package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"charm.land/fang/v2"
	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/ui"
)

var rootCmd = &cobra.Command{
	Use:   "crannog",
	Short: "Let coding agents work autonomously in sandboxes",
	Long: `crannog lets coding agents work autonomously in sandboxes.

Like its namesake, an island dwelling in a lake, a crannog is isolated from its surroundings. The only ways in and out are causeways you control: git, a network proxy and, optionally, volume mounts.`,
	SilenceUsage:      true,
	SilenceErrors:     true,
	CompletionOptions: cobra.CompletionOptions{HiddenDefaultCmd: true},
}

// exitCode is crannog's exit code if the command succeeded, e.g. the exit
// code of a session.
var exitCode int

// Execute runs the root command. Errors exit with 1.
func Execute() {
	if err := executeWithFang(context.Background()); err != nil {
		os.Exit(1)
	}
	os.Exit(exitCode)
}

// executeWithFang runs the root command through fang (ADR 0001): styled
// help and errors, --version, and the hidden commands help, completion
// and man.
func executeWithFang(ctx context.Context) error {
	// Cobra's help command shows the usage of an unknown topic: fang's
	// help instead, which leaves the hidden commands out.
	rootCmd.SetUsageFunc(func(c *cobra.Command) error {
		c.HelpFunc()(c, nil)
		return nil
	})
	rootCmd.InitDefaultHelpCmd()
	for _, c := range rootCmd.Commands() {
		if c.Name() == "help" {
			c.Hidden = true
		}
	}
	return fang.Execute(ctx, rootCmd, fang.WithVersion(Version()), fang.WithErrorHandler(printError))
}

// printError prints the error of a command: Aborted. for a declined
// question or Ctrl-C during a step, the bare message without a terminal,
// else fang's styled error. fang ends the message with a period, so one
// already there goes, as do trailing newlines (after Cobra's suggestions).
func printError(w io.Writer, styles fang.Styles, err error) {
	switch {
	case errors.Is(err, ui.ErrDeclined), errors.Is(err, ui.ErrInterrupted):
		fmt.Fprintln(w, "Aborted.")
	case !ui.IsTerminal(rootCmd.ErrOrStderr()):
		// fang means to do the same, but checks the writer it wraps
		// stderr in, which is never a terminal.
		fmt.Fprintln(w, err)
	default:
		styles.ErrorText = styles.ErrorText.Transform(capitalize)
		fang.DefaultErrorHandler(w, styles, errors.New(strings.TrimSuffix(strings.TrimRight(err.Error(), "\n"), ".")))
	}
}

// newUI returns the UI for a command; yes answers confirmations.
func newUI(yes bool) *ui.UI {
	return &ui.UI{Prompter: ui.Terminal{}, Out: os.Stderr, Yes: yes}
}

// capitalize capitalizes the first word of an error for fang, if it is a
// plain word: fang would capitalize any, also a branch, a path or a key
// such as session.command.
func capitalize(s string) string {
	word, _, _ := strings.Cut(s, " ")
	if word == "" || strings.TrimFunc(word, func(r rune) bool { return r >= 'a' && r <= 'z' }) != "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// messages returns a UI that only prints messages, to cmd's stderr.
func messages(cmd *cobra.Command) *ui.UI {
	return &ui.UI{Out: cmd.ErrOrStderr()}
}

// addYesFlag adds --yes to a command that asks confirmations.
func addYesFlag(c *cobra.Command, yes *bool) {
	c.Flags().BoolVarP(yes, "yes", "y", false, "answer confirmations with yes (never approves a setup)")
}
