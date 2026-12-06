package cmd

import "github.com/hettiger/crannog/internal/crannog"

var openPostgresCmd = newOpenCommand(crannog.Postgres, schemeHelp{
	short: "Open the crannog's PostgreSQL server in a database client",
	long: `Opens postgres://postgres@<address>:5432 of the running crannog of a
branch, by default the checked-out one, in the database client macOS hands
such URLs to. --port (-p) changes the port. crannog checks first that
something accepts connections there. The setup must run the server on all
addresses, with postgres connecting from any address without a password.`,
	example: `  crannog open postgres
  crannog open postgres feature/x -p 5433`,
})

func init() {
	openCmd.AddCommand(openPostgresCmd)
}
