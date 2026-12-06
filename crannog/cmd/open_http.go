package cmd

import "github.com/hettiger/crannog/internal/crannog"

var openHTTPCmd = newOpenCommand(crannog.HTTP, schemeHelp{
	short: "Open http://<address> of the crannog in the browser",
	long: `Opens http://<address> of the running crannog of a branch, by default the
checked-out one, in the browser: the crannog's address on its network,
which the Mac reaches. --port (-p) adds a port. crannog checks first that
something accepts connections on the port, 80 by default, and fails
otherwise; which server answers is up to the crannog's setup.`,
	example: `  crannog open http
  crannog open http -p 8080`,
})

func init() {
	openCmd.AddCommand(openHTTPCmd)
}
