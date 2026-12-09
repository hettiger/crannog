package cmd

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/crannog"
	"github.com/hettiger/crannog/internal/ui"
)

func TestPasteArgs(t *testing.T) {
	assert.NoError(t, pasteCmd.Args(pasteCmd, nil))
	assert.NoError(t, pasteCmd.Args(pasteCmd, []string{"feature/x"}))
	assert.Error(t, pasteCmd.Args(pasteCmd, []string{"a", "b"}))
}

// The paths go to stdout and to the clipboard, the message to stderr.
func TestPrintPasted(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var clipboard string
	copyText := func(s string) error { clipboard = s; return nil }
	pasted := crannog.Pasted{Paths: []string{"/tmp/crannog-paste/x/My Shot.png", "/tmp/crannog-paste/x/a.md"}}

	require.NoError(t, printPasted(&stdout, &ui.UI{Out: &stderr}, pasted, copyText))
	assert.Equal(t, `/tmp/crannog-paste/x/My\ Shot.png /tmp/crannog-paste/x/a.md`+"\n", stdout.String())
	assert.Equal(t, `/tmp/crannog-paste/x/My\ Shot.png /tmp/crannog-paste/x/a.md`, clipboard)
	assert.Equal(t, "The paths are on the clipboard: paste them into the session with Cmd+V\n", stderr.String())

	stderr.Reset()
	require.NoError(t, printPasted(&bytes.Buffer{}, &ui.UI{Out: &stderr}, crannog.Pasted{Paths: []string{"/tmp/crannog-paste/x/clipboard.png"}}, copyText))
	assert.Equal(t, "The path is on the clipboard: paste it into the session with Cmd+V\n", stderr.String())

	failing := func(string) error { return errors.New("cannot copy to the clipboard: no pasteboard") }
	assert.EqualError(t, printPasted(&bytes.Buffer{}, &ui.UI{Out: &stderr}, pasted, failing), "cannot copy to the clipboard: no pasteboard")
}
