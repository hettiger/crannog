package main

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/macos"
)

func TestRunPasteboardRead(t *testing.T) {
	var out bytes.Buffer
	read := func() (macos.Pasteboard, error) { return macos.Pasteboard{Files: []string{"/a b"}}, nil }
	require.NoError(t, run([]string{"pasteboard", "read"}, &out, read))
	assert.Equal(t, "files\n/a b\x00", out.String())

	out.Reset()
	failing := func() (macos.Pasteboard, error) { return macos.Pasteboard{}, errors.New("no pasteboard") }
	assert.EqualError(t, run([]string{"pasteboard", "read"}, &out, failing), "no pasteboard")
	assert.Empty(t, out.String())
}

func TestRunRefusesOtherArguments(t *testing.T) {
	read := func() (macos.Pasteboard, error) {
		t.Fatal("read")
		return macos.Pasteboard{}, nil
	}
	for _, args := range [][]string{nil, {"pasteboard"}, {"pasteboard", "write"}, {"pasteboard", "read", "x"}} {
		assert.EqualError(t, run(args, &bytes.Buffer{}, read), "usage: crannog-macos pasteboard read (run by crannog paste)", args)
	}
}
