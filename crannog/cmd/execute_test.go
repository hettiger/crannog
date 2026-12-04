package cmd

import (
	"io"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// execute runs crannog with args and returns its error. Flags keep their
// values between runs, so it resets those of open, url, ssh and secret before
// the run and when the test ends.
// pflag keeps the position of a -- too: args with -- break later runs.
func execute(t *testing.T, args ...string) error {
	t.Helper()
	resetFlags()
	t.Cleanup(resetFlags)
	rootCmd.SetOut(io.Discard)
	rootCmd.SetErr(io.Discard)
	rootCmd.SetArgs(args)
	return rootCmd.Execute()
}

func resetFlags() {
	rootCmd.SetOut(nil)
	rootCmd.SetErr(nil)
	rootCmd.SetArgs(nil)
	sshHost, sshPath, sshHostPath, sshCopy = false, false, false, false
	for _, c := range append(openCmd.Commands(), urlCmd.Commands()...) {
		c.Flags().VisitAll(func(f *pflag.Flag) {
			_ = f.Value.Set(f.DefValue)
			f.Changed = false
		})
	}
	for _, c := range []string{"host", "path", "hostpath", "copy"} {
		sshCmd.Flags().Lookup(c).Changed = false
	}
	secretGlobal, secretRepository, secretCrannog, secretAll = false, false, false, false
	for _, c := range []*cobra.Command{secretSetCmd, secretForgetCmd, secretListCmd} {
		c.Flags().VisitAll(func(f *pflag.Flag) { f.Changed = false })
	}
}
