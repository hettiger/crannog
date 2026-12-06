package cmd

import "github.com/hettiger/crannog/internal/crannog"

var urlMySQLCmd = newURLCommand(crannog.MySQL, schemeHelp{
	short: "Print mysql://root@<address>:3306 of the crannog",
	long: `Prints mysql://root@<address>:3306 of the running crannog of a branch, by
default the checked-out one. --port (-p) changes the port, --copy (-c)
also copies the URL to the clipboard. Nothing has to answer there.`,
	example: `  crannog url mysql -c`,
})

func init() {
	urlCmd.AddCommand(urlMySQLCmd)
}
