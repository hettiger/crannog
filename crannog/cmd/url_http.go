package cmd

import "github.com/hettiger/crannog/internal/crannog"

var urlHTTPCmd = newURLCommand(crannog.HTTP, schemeHelp{
	short: "Print http://<address> of the crannog",
	long: `Prints http://<address> of the running crannog of a branch, by default the
checked-out one: the crannog's address on its network, which the Mac
reaches. --port (-p) adds a port, --copy (-c) also copies the URL to the
clipboard. Nothing has to answer there.`,
	example: `  curl -s "$(crannog url http -p 8080)/health"`,
})

func init() {
	urlCmd.AddCommand(urlHTTPCmd)
}
