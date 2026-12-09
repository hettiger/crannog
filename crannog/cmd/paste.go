package cmd

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
	"github.com/hettiger/crannog/internal/pbcopy"
	"github.com/hettiger/crannog/internal/ui"
)

var pasteCmd = &cobra.Command{
	Use:   "paste [branch]",
	Short: "Paste files or an image from the clipboard into crannog",
	Long: `Copies what is on your clipboard into the running crannog of a branch, by
default the checked-out one, for its agent:

  - the files and folders you copied in the Finder, with everything in
    them, if there are any
  - otherwise an image, e.g. a screenshot, as clipboard.png

Each paste gets a directory of its own in /tmp/crannog-paste, gone when
the crannog stops. crannog paste prints the paths of the items there and
puts them on the clipboard, escaped like files dropped on a terminal:
paste them into the agent's session with Cmd+V, and the agent attaches an
image or reads the files.

A stopped crannog is not started. The crannog's image needs tar.`,
	Example: `  crannog paste
  crannog paste feature/x`,
	Args:              cobra.MaximumNArgs(1),
	ValidArgsFunction: completeFirstArg(startBranches),
	RunE: func(cmd *cobra.Command, args []string) error {
		u := newUI(false)
		m, err := crannog.New(u)
		if err != nil {
			return err
		}
		pasted, err := m.Paste(firstArg(args))
		if err != nil {
			return err
		}
		return printPasted(cmd.OutOrStdout(), u, pasted, pbcopy.Copy)
	},
}

func init() {
	rootCmd.AddCommand(pasteCmd)
}

// printPasted prints the paths of a paste to w and puts them on the
// clipboard with copyText.
func printPasted(w io.Writer, u *ui.UI, pasted crannog.Pasted, copyText func(string) error) error {
	text := pasted.Text()
	if _, err := fmt.Fprintln(w, text); err != nil {
		return err
	}
	if err := copyText(text); err != nil {
		return err
	}
	if len(pasted.Paths) == 1 {
		u.Info("The path is on the clipboard: paste it into the session with Cmd+V")
	} else {
		u.Info("The paths are on the clipboard: paste them into the session with Cmd+V")
	}
	return nil
}
