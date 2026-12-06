package cmd

import "github.com/hettiger/crannog/internal/crannog"

var openHTTPSCmd = newOpenCommand(crannog.HTTPS, schemeHelp{
	short: "Open https://<address> of the crannog in the browser",
	long: `Opens https://<address> of the running crannog of a branch, by default the
checked-out one, in the browser: the crannog's address on its network,
which the Mac reaches. --port (-p) adds a port. crannog checks first that
something accepts connections on the port, 443 by default, and fails
otherwise; which server answers is up to the crannog's setup.`,
	example: `  crannog open https
  crannog open https feature/x -p 8443`,
})

func init() {
	openCmd.AddCommand(openHTTPSCmd)
}
