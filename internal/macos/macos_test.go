package macos

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/testfs"
)

// fakeProgram makes crannog-macos a script that runs script.
func fakeProgram(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	testfs.WriteFile(t, testfs.Root(t, dir), Program, "#!/bin/sh\n"+script+"\n", 0o755)
	saved := program
	program = filepath.Join(dir, Program)
	t.Cleanup(func() { program = saved })
	return dir
}

// What crannog-macos writes, crannog reads.
func TestPasteboardRoundTrip(t *testing.T) {
	for name, p := range map[string]Pasteboard{
		"files": {Files: []string{"/Users/a/My Shot.png", "/Users/a/notes\x01.md", "/Users/a/examples"}},
		"png":   {PNG: []byte("\x89PNG\r\n\x1a\n\x00data")},
		"none":  {},
	} {
		var b bytes.Buffer
		require.NoError(t, WritePasteboard(&b, p), name)
		got, err := parsePasteboard(b.Bytes())
		require.NoError(t, err, name)
		assert.Equal(t, p, got, name)
	}
}

func TestWritePasteboardFormat(t *testing.T) {
	var b bytes.Buffer
	require.NoError(t, WritePasteboard(&b, Pasteboard{Files: []string{"/a", "/b c"}}))
	assert.Equal(t, "files\n/a\x00/b c\x00", b.String())
	b.Reset()
	require.NoError(t, WritePasteboard(&b, Pasteboard{PNG: []byte("PNG")}))
	assert.Equal(t, "png\nPNG", b.String())
	b.Reset()
	require.NoError(t, WritePasteboard(&b, Pasteboard{}))
	assert.Equal(t, "none\n", b.String())

	assert.Error(t, WritePasteboard(&b, Pasteboard{Files: []string{"/a"}, PNG: []byte("PNG")}), "files or an image, not both")
	assert.Error(t, WritePasteboard(&b, Pasteboard{Files: []string{"/a\x00b"}}), "NUL ends a path")
	assert.Error(t, WritePasteboard(&b, Pasteboard{Files: []string{""}}))
}

func TestParsePasteboardRefusesTheUnknown(t *testing.T) {
	for _, out := range []string{"", "files", "files\n/a", "files\n\x00", "pdf\n%PDF", "png\n", "none\nx"} {
		_, err := parsePasteboard([]byte(out))
		assert.Error(t, err, "%q", out)
	}
}

func TestReadPasteboard(t *testing.T) {
	fakeProgram(t, `[ "$*" = "pasteboard read" ] || exit 2; printf 'files\n/Users/a/x.png\0'`)
	p, err := Client{}.ReadPasteboard(context.Background())
	require.NoError(t, err)
	assert.Equal(t, Pasteboard{Files: []string{"/Users/a/x.png"}}, p)

	fakeProgram(t, `echo "no pasteboard" >&2; exit 1`)
	_, err = Client{}.ReadPasteboard(context.Background())
	assert.EqualError(t, err, "cannot read the clipboard: no pasteboard")
}

// A missing crannog-macos is an incomplete installation.
func TestReadPasteboardWithoutTheProgram(t *testing.T) {
	saved := program
	program = filepath.Join(t.TempDir(), Program)
	t.Cleanup(func() { program = saved })
	_, err := Client{}.ReadPasteboard(context.Background())
	assert.ErrorContains(t, err, program+" is missing: install crannog again with install.sh, which needs the Xcode Command Line Tools (xcode-select --install)")
}

// Tests never run a program outside the temporary directory, like the
// real crannog-macos.
func TestProgramOutsideTheTempDirIsRefused(t *testing.T) {
	saved := program
	program = "/bin/sh"
	t.Cleanup(func() { program = saved })
	_, err := Client{}.ReadPasteboard(context.Background())
	assert.ErrorContains(t, err, "tests must run a fake crannog-macos in a temporary directory, not /bin/sh")
}

// Without a fake, crannog-macos is the one next to the running binary.
func TestProgramNextToTheExecutable(t *testing.T) {
	p, err := path()
	require.NoError(t, err)
	assert.Equal(t, Program, filepath.Base(p))
}
