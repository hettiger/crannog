// Package tar runs tar, the archiver of macOS (bsdtar), to pack the files
// the user pastes into a crannog (ADR 0037). It is the one place crannog
// starts tar (ADR 0031). crannog itself never opens these files.
package tar

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hettiger/crannog/internal/hostfs"
)

// program is the path of tar. Tests replace it with a fake.
var program = "/usr/bin/tar"

// Item is a file or folder to pack, as Name in the archive.
type Item struct {
	// Dir is the absolute path of the directory it is in.
	Dir string
	// Name is its name in Dir.
	Name string
}

// Packer packs files with tar.
type Packer struct{}

// Pack writes a tar archive of items to w, in GNU format, which tar on
// Linux reads without warnings, and without macOS metadata (AppleDouble
// files, extended attributes, ACLs, file flags). Folders are packed with
// everything in them; symlinks are packed as symlinks.
func (Packer) Pack(ctx context.Context, items []Item, w io.Writer) error {
	if len(items) == 0 {
		return errors.New("nothing to pack")
	}
	args := []string{"-c", "-f", "-", "--format", "gnutar", "--no-mac-metadata", "--no-xattrs", "--no-acls", "--no-fflags"}
	for _, it := range items {
		if !filepath.IsAbs(it.Dir) || it.Name == "" || it.Name == "." || it.Name == ".." || strings.ContainsRune(it.Name, filepath.Separator) {
			return fmt.Errorf("cannot pack %q in %q", it.Name, it.Dir)
		}
		// ./ keeps a name that starts with - or @ from being read as an
		// option or an archive to include.
		args = append(args, "-C", it.Dir, "./"+it.Name)
	}
	if testing.Testing() {
		ok, err := hostfs.BelowTestTempDir(program)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("tests must run a fake tar in a temporary directory, not %s", program)
		}
	}
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Stdout = w
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("cannot pack the files: %s", msg)
	}
	return nil
}
