package tar

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/testfs"
)

// fakeTar makes tar a script that runs script.
func fakeTar(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	testfs.WriteFile(t, testfs.Root(t, dir), "tar", "#!/bin/sh\n"+script+"\n", 0o755)
	saved := program
	program = filepath.Join(dir, "tar")
	t.Cleanup(func() { program = saved })
}

// Each item is packed under its name, from its directory, without macOS
// metadata; names that look like options or archives stay names.
func TestPack(t *testing.T) {
	fakeTar(t, `for a in "$@"; do printf '%s|' "$a"; done`)
	var out bytes.Buffer
	items := []Item{{Dir: "/Users/a/Desktop", Name: "My Shot.png"}, {Dir: "/Users/a", Name: "-x"}, {Dir: "/Users/a", Name: "@list"}}
	require.NoError(t, Packer{}.Pack(context.Background(), items, &out))
	assert.Equal(t, "-c|-f|-|--format|gnutar|--no-mac-metadata|--no-xattrs|--no-acls|--no-fflags|"+
		"-C|/Users/a/Desktop|./My Shot.png|-C|/Users/a|./-x|-C|/Users/a|./@list|", out.String())
}

func TestPackFails(t *testing.T) {
	fakeTar(t, `echo "tar: ./x: Cannot stat: No such file or directory" >&2; exit 1`)
	err := Packer{}.Pack(context.Background(), []Item{{Dir: "/a", Name: "x"}}, &bytes.Buffer{})
	assert.EqualError(t, err, "cannot pack the files: tar: ./x: Cannot stat: No such file or directory")

	for _, it := range []Item{{Dir: "a", Name: "x"}, {Dir: "/a", Name: ""}, {Dir: "/a", Name: "b/c"}, {Dir: "/a", Name: ".."}, {Dir: "/a", Name: "."}} {
		assert.Error(t, Packer{}.Pack(context.Background(), []Item{it}, &bytes.Buffer{}), "%+v", it)
	}
	assert.Error(t, Packer{}.Pack(context.Background(), nil, &bytes.Buffer{}), "nothing to pack")
}

// Tests never run a program outside the temporary directory, like the
// real tar.
func TestTarOutsideTheTempDirIsRefused(t *testing.T) {
	saved := program
	program = "/bin/sh"
	t.Cleanup(func() { program = saved })
	err := Packer{}.Pack(context.Background(), []Item{{Dir: "/a", Name: "x"}}, &bytes.Buffer{})
	assert.ErrorContains(t, err, "tests must run a fake tar in a temporary directory, not /bin/sh")
}
