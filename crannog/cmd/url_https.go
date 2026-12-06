package cmd

import "github.com/hettiger/crannog/internal/crannog"

var urlHTTPSCmd = newURLCommand(crannog.HTTPS, schemeHelp{
	short: "Print https://<address> of the crannog",
	long: `Prints https://<address> of the running crannog of a branch, by default the
checked-out one: the crannog's address on its network, which the Mac
reaches. --port (-p) adds a port, --copy (-c) also copies the URL to the
clipboard. Nothing has to answer there.`,
	example: `  curl -s "$(crannog url https)/health"
  crannog url https -c -p 8443`,
})

func init() {
	urlCmd.AddCommand(urlHTTPSCmd)
}
