package crannog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/macos"
	"github.com/hettiger/crannog/internal/runtime"
	"github.com/hettiger/crannog/internal/tar"
	"github.com/hettiger/crannog/internal/testfs"
)

// fakePasteboard stands in for crannog-macos.
type fakePasteboard struct {
	p   macos.Pasteboard
	err error
}

func (f *fakePasteboard) ReadPasteboard(ctx context.Context) (macos.Pasteboard, error) {
	return f.p, f.err
}

// fakePacker stands in for tar: it writes the names of the items as the
// archive and records them, with the content of a pasted image.
type fakePacker struct {
	t     *testing.T
	items []tar.Item
	image string
	err   error
}

func (f *fakePacker) Pack(ctx context.Context, items []tar.Item, w io.Writer) error {
	f.items = items
	for _, it := range items {
		if it.Name == pastedImage {
			f.image = testfs.ReadFile(f.t, testfs.Root(f.t, it.Dir), it.Name)
		}
		if _, err := fmt.Fprintf(w, "[%s]", it.Name); err != nil {
			return err
		}
	}
	return f.err
}

// pasteFixture prepares the crannog of main as running with a session, and
// the fakes of the clipboard and tar.
func pasteFixture(t *testing.T, p macos.Pasteboard) (*fixture, *fakePasteboard, *fakePacker) {
	f := newFixture(t)
	tg := f.existing("main", defaultSetup(t))
	f.running(tg)
	sess, _, err := tg.dir.registerSession("true", false)
	require.NoError(t, err)
	t.Cleanup(func() { sess.Unlock() })
	pb := &fakePasteboard{p: p}
	pk := &fakePacker{t: t}
	f.m.Pasteboard, f.m.Packer = pb, pk
	return f, pb, pk
}

// pasteDirPattern matches a paste's directory: a UUID of version 7.
var pasteDirPattern = regexp.MustCompile(`^/tmp/crannog-paste/[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestPasteFiles(t *testing.T) {
	f, _, pk := pasteFixture(t, macos.Pasteboard{Files: []string{"/Users/a/Desktop/My Shot.png", "/Users/a/notes.md", "/Users/a/examples/"}})

	pasted, err := f.m.Paste("")
	require.NoError(t, err, f.out.String())
	assert.Equal(t, []tar.Item{{Dir: "/Users/a/Desktop", Name: "My Shot.png"}, {Dir: "/Users/a", Name: "notes.md"}, {Dir: "/Users/a", Name: "examples"}}, pk.items)
	require.Len(t, pasted.Paths, 3)
	dir := filepath.Dir(pasted.Paths[0])
	assert.Regexp(t, pasteDirPattern, dir)
	assert.Equal(t, []string{dir + "/My Shot.png", dir + "/notes.md", dir + "/examples"}, pasted.Paths)
	assert.Equal(t, dir+`/My\ Shot.png `+dir+"/notes.md "+dir+"/examples", pasted.Text())

	tg := f.target("main")
	assert.Equal(t, "[My Shot.png][notes.md][examples]", f.rt.pasted[tg.names.Container], "the archive went to the crannog")
	assert.Contains(t, f.out.String(), "✓ Pasted 3 items into the crannog of main")

	again, err := f.m.Paste("")
	require.NoError(t, err)
	assert.NotEqual(t, dir, filepath.Dir(again.Paths[0]), "every paste has a directory of its own")
	assert.Less(t, dir, filepath.Dir(again.Paths[0]), "sorted by time")
}

func TestPasteImage(t *testing.T) {
	f, _, pk := pasteFixture(t, macos.Pasteboard{PNG: []byte("\x89PNG data")})
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)

	pasted, err := f.m.Paste("main")
	require.NoError(t, err, f.out.String())
	require.Len(t, pk.items, 1)
	assert.Equal(t, "\x89PNG data", pk.image)
	require.Len(t, pasted.Paths, 1)
	assert.Regexp(t, pasteDirPattern, filepath.Dir(pasted.Paths[0]))
	assert.Equal(t, "clipboard.png", filepath.Base(pasted.Paths[0]))
	assert.Contains(t, f.out.String(), "✓ Pasted the image into the crannog of main")

	assert.Equal(t, tmp, filepath.Dir(pk.items[0].Dir))
	assert.False(t, testfs.Exists(t, testfs.Root(t, tmp), filepath.Base(pk.items[0].Dir)), "the temporary directory is removed")
}

func TestPasteNothing(t *testing.T) {
	f, _, pk := pasteFixture(t, macos.Pasteboard{})

	_, err := f.m.Paste("")
	assert.EqualError(t, err, "the clipboard has neither files nor an image")
	assert.Nil(t, pk.items)
	assert.Empty(t, f.rt.pasted)
}

func TestPasteRefusesNames(t *testing.T) {
	for files, msg := range map[string]string{
		"/a/x.png\x00/b/x.png": `cannot paste two items named "x.png"`,
		"/":                    `cannot paste "/"`,
		"relative/x":           `cannot paste "relative/x": not an absolute path`,
		"/a/new\nline":         `cannot paste "/a/new\nline": its name has a control character`,
	} {
		f, _, pk := pasteFixture(t, macos.Pasteboard{Files: splitNUL(files)})
		_, err := f.m.Paste("")
		assert.EqualError(t, err, msg)
		assert.Nil(t, pk.items, files)
	}
}

func splitNUL(s string) []string {
	var out []string
	start := 0
	for i := range len(s) {
		if s[i] == 0 {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

func TestPasteIntoAStoppedCrannog(t *testing.T) {
	f := newFixture(t)
	f.existing("main", defaultSetup(t))
	pk := &fakePacker{t: t}
	f.m.Pasteboard, f.m.Packer = &fakePasteboard{p: macos.Pasteboard{Files: []string{"/a/x"}}}, pk

	_, err := f.m.Paste("")
	assert.EqualError(t, err, "the crannog of main is not running; crannog checkout starts it")
	assert.Nil(t, pk.items)
	assert.Empty(t, f.rt.callsWith("start"), "nothing is started")
}

// A running crannog without a session is stopped by the repair first.
func TestPasteIntoAnIdleCrannog(t *testing.T) {
	f := newFixture(t)
	f.running(f.existing("main", defaultSetup(t)))
	f.m.Pasteboard, f.m.Packer = &fakePasteboard{p: macos.Pasteboard{Files: []string{"/a/x"}}}, &fakePacker{t: t}

	_, err := f.m.Paste("")
	assert.EqualError(t, err, "the crannog of main is not running; crannog checkout starts it")
}

func TestPasteWithoutACrannog(t *testing.T) {
	f, pb, _ := pasteFixture(t, macos.Pasteboard{Files: []string{"/a/x"}})
	_, err := f.m.Paste("other")
	assert.EqualError(t, err, "there is no crannog for other")

	pb.err = errors.New("cannot read the clipboard: no pasteboard")
	_, err = f.m.Paste("")
	assert.EqualError(t, err, "cannot read the clipboard: no pasteboard")
}

func TestPasteFails(t *testing.T) {
	f, _, pk := pasteFixture(t, macos.Pasteboard{Files: []string{"/a/x"}})
	pk.err = errors.New("cannot pack the files: tar: ./x: Cannot stat")
	_, err := f.m.Paste("")
	assert.EqualError(t, err, "cannot pack the files: tar: ./x: Cannot stat")
	assert.Empty(t, f.rt.pasted, "nothing reaches the crannog")

	pk.err = nil
	f.rt.execHook = func(name string, args []string) error {
		return &runtime.Error{Args: append([]string{"exec", name}, args...), Stderr: "the crannog's image has no tar", Err: errors.New("exit status 1")}
	}
	_, err = f.m.Paste("")
	assert.EqualError(t, err, "cannot unpack in the crannog: the crannog's image has no tar")
}
