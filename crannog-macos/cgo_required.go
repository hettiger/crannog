//go:build darwin && !cgo

package main

// crannog-macos reaches AppKit through cgo, which needs a C compiler: the
// Xcode Command Line Tools (ADR 0038). Built without cgo, this name is
// undefined, and the build error says why.
var _ = crannogMacOSNeedsCgoAndTheXcodeCommandLineTools
