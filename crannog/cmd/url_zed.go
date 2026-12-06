package cmd

import "github.com/hettiger/crannog/internal/crannog"

var urlZedCmd = newURLCommand(crannog.Zed, schemeHelp{
	short: "Print Zed's URL of the repository in the crannog",
	long: `Prints zed://ssh/<host><path>, the URL that opens the repository in the
crannog of a branch, by default the checked-out one, in Zed. --copy (-c)
also copies it to the clipboard. The crannog need not run, and crannog
does not check that ssh reaches it.`,
	example: `  crannog url zed -c`,
})

func init() {
	urlCmd.AddCommand(urlZedCmd)
}
