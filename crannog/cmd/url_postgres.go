package cmd

import "github.com/hettiger/crannog/internal/crannog"

var urlPostgresCmd = newURLCommand(crannog.Postgres, schemeHelp{
	short: "Print postgres://postgres@<address>:5432 of the crannog",
	long: `Prints postgres://postgres@<address>:5432 of the running crannog of a
branch, by default the checked-out one. --port (-p) changes the port,
--copy (-c) also copies the URL to the clipboard. Nothing has to answer
there.`,
	example: `  psql "$(crannog url postgres)/app"
  crannog url postgres -c`,
})

func init() {
	urlCmd.AddCommand(urlPostgresCmd)
}
