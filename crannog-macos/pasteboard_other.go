//go:build !darwin

package main

import (
	"errors"

	"github.com/hettiger/crannog/internal/macos"
)

// readPasteboard needs AppKit: outside macOS, crannog-macos builds only
// for its tests (ADR 0038).
func readPasteboard() (macos.Pasteboard, error) {
	return macos.Pasteboard{}, errors.New("crannog-macos runs only on macOS")
}
