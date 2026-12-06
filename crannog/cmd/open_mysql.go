package cmd

import "github.com/hettiger/crannog/internal/crannog"

var openMySQLCmd = newOpenCommand(crannog.MySQL, schemeHelp{
	short: "Open the crannog's MySQL server in a database client",
	long: `Opens mysql://root@<address>:3306 of the running crannog of a branch, by
default the checked-out one, in the database client macOS hands such URLs
to. --port (-p) changes the port. crannog checks first that something
accepts connections there. The setup must run the server on all
addresses, with root connecting from any address without a password.`,
	example: `  crannog open mysql
  crannog open mysql feature/x -p 3307`,
})

func init() {
	openCmd.AddCommand(openMySQLCmd)
}
