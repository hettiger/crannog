// crannog-macos is crannog's way into the frameworks of macOS, through
// cgo (ADR 0038). crannog runs it; it has one subcommand per task:
//
//	crannog-macos pasteboard read
//
// prints the files or the image on the clipboard for crannog paste
// (ADR 0037), in the format of macos.WritePasteboard. It writes no files.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/hettiger/crannog/internal/macos"
	"github.com/hettiger/crannog/internal/seatbelt"
)

func main() {
	// Nothing runs before Seatbelt is active (ADR 0030).
	err := seatbelt.Enter()
	if err == nil {
		err = run(os.Args[1:], os.Stdout, readPasteboard)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, macos.Program+":", err)
		os.Exit(1)
	}
}

// run runs the subcommand in args, writing its output to w. read reads
// the pasteboard.
func run(args []string, w io.Writer, read func() (macos.Pasteboard, error)) error {
	if len(args) != 2 || args[0] != "pasteboard" || args[1] != "read" {
		return errors.New("usage: crannog-macos pasteboard read (run by crannog paste)")
	}
	p, err := read()
	if err != nil {
		return err
	}
	return macos.WritePasteboard(w, p)
}
