package cmd

import "github.com/hettiger/crannog/internal/crannog"

var openZedCmd = newOpenCommand(crannog.Zed, schemeHelp{
	short: "Open the repository in the crannog in Zed",
	long: `Opens the repository in the running crannog of a branch, by default the
checked-out one, in Zed, as a remote project over SSH
(zed://ssh/<host><path>). crannog checks first, as crannog ssh does, that
ssh reaches the crannog, which needs this line at the top of
~/.ssh/config:

  Include ~/.crannog/ssh/config`,
	example: `  crannog open zed
  crannog open zed feature/x`,
})

func init() {
	openCmd.AddCommand(openZedCmd)
}
