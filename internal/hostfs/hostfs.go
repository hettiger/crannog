// Package hostfs anchors crannog's file system access on the host
// (ADR 0013). There are three anchors: the crannog home ~/.crannog,
// .crannog/ in a worktree and temporary directories crannog creates. Only
// this package decides where they are and opens them; all other code works
// within a root it gets from here, so a path can never lead outside of an
// anchor.
package hostfs

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// SetupDir is the name of the setup directory in a worktree.
const SetupDir = ".crannog"

// OpenCrannogHome opens the crannog home ~/.crannog of the current user
// as a root, creating it readable by the user only if it is missing.
func OpenCrannogHome() (*os.Root, error) {
	dir, err := crannogHome()
	if err != nil {
		return nil, err
	}
	return os.OpenRoot(dir)
}

// crannogHome returns the path of the crannog home, creating it readable
// by the user only if it is missing.
func crannogHome() (string, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot find the home directory: %w", err)
	}
	if testing.Testing() {
		if err := checkTestHome(h); err != nil {
			return "", err
		}
	}
	dir := filepath.Join(h, ".crannog")
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	return dir, nil
}

// Locations are the places on the host crannog writes to, as absolute
// paths with symlinks resolved. Seatbelt allows writes nowhere else
// (ADR 0030).
type Locations struct {
	// Home is the user's home directory. It is not writable; paths in it
	// that are follow from it.
	Home string
	// CrannogHome is the crannog home, created if it was missing.
	CrannogHome string
	// TempDir is the user's temporary directory.
	TempDir string
	// Worktree is the top of the current worktree. Seatbelt lets git
	// write all of it; crannog's own file access in it stays in the setup
	// directory and its temporary siblings (Worktree). Empty outside of a
	// worktree.
	Worktree string
	// GitDir is the common git directory of the repository. Empty outside
	// of a repository.
	GitDir string
}

// Locate resolves the locations for the worktree and the common git
// directory of the current repository; both may be empty.
func Locate(worktree, gitDir string) (Locations, error) {
	var l Locations
	h, err := os.UserHomeDir()
	if err != nil {
		return l, fmt.Errorf("cannot find the home directory: %w", err)
	}
	ch, err := crannogHome()
	if err != nil {
		return l, err
	}
	for _, p := range []struct {
		dst *string
		dir string
	}{{&l.Home, h}, {&l.CrannogHome, ch}, {&l.TempDir, os.TempDir()}, {&l.Worktree, worktree}, {&l.GitDir, gitDir}} {
		if p.dir == "" {
			continue
		}
		abs, err := filepath.Abs(p.dir)
		if err != nil {
			return l, err
		}
		if *p.dst, err = filepath.EvalSymlinks(abs); err != nil {
			return l, err
		}
	}
	// A worktree or git directory that contains the home directory would
	// make all of it writable, and the self-test would fail.
	if contains(l.Worktree, l.Home) {
		return l, fmt.Errorf("crannog does not run in a git worktree that contains the home directory: %s", l.Worktree)
	}
	if contains(l.GitDir, l.Home) {
		return l, fmt.Errorf("crannog does not run in a repository whose git directory contains the home directory: %s", l.GitDir)
	}
	return l, nil
}

// contains reports whether dir is or contains p. Both are absolute paths
// with symlinks resolved; an empty dir contains nothing.
func contains(dir, p string) bool {
	if dir == "" {
		return false
	}
	rel, err := filepath.Rel(dir, p)
	return err == nil && filepath.IsLocal(rel)
}

// testTempDir is the user's temporary directory with symlinks resolved, taken
// once in a test binary before any test can change $TMPDIR.
var testTempDir, testTempDirErr = resolveTestTempDir()

func resolveTestTempDir() (string, error) {
	if !testing.Testing() {
		return "", errors.New("the test temporary directory is only available in tests")
	}
	return filepath.EvalSymlinks(os.TempDir())
}

// BelowTestTempDir reports whether p is below the temporary directory
// the tests started with, with symlinks resolved. Outside of tests it
// fails.
func BelowTestTempDir(p string) (bool, error) {
	if testTempDirErr != nil {
		return false, testTempDirErr
	}
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil {
		return false, err
	}
	rel, err := filepath.Rel(testTempDir, resolved)
	return err == nil && rel != "." && filepath.IsLocal(rel), nil
}

// checkTestHome fails unless the home directory h is below the temporary
// directory, with symlinks resolved, so tests never touch the user's
// crannog home.
func checkTestHome(h string) error {
	ok, err := BelowTestTempDir(h)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("tests must set HOME to a temporary directory, not %s", h)
	}
	return nil
}

// Worktree is a git worktree on the host. Only its setup directory and
// temporary siblings of it can be accessed.
type Worktree struct {
	root *os.Root
}

// OpenWorktree opens the worktree at dir. dir must be the top of a git
// worktree with a .git entry; a worktree whose git dir is only set by
// GIT_DIR or core.worktree is not supported. That error is not an
// fs.ErrNotExist, so it is not mistaken for a missing setup directory.
func OpenWorktree(dir string) (*Worktree, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	if _, err := root.Lstat(".git"); err != nil {
		root.Close()
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s is not the top of a git worktree: it has no .git", dir)
		}
		return nil, err
	}
	return &Worktree{root: root}, nil
}

// Close closes the worktree.
func (w *Worktree) Close() error { return w.root.Close() }

// LstatSetup returns information about the setup directory without
// following a symlink.
func (w *Worktree) LstatSetup() (fs.FileInfo, error) { return w.root.Lstat(SetupDir) }

// OpenSetup opens the setup directory as a root, see OpenDir.
func (w *Worktree) OpenSetup() (*os.Root, error) { return OpenDir(w.root, SetupDir, false) }

// SetupTemp is a temporary sibling .crannog.tmp-* of the setup directory,
// used to replace it.
type SetupTemp struct {
	*os.Root
	// Dir is the directory's absolute path, for messages.
	Dir  string
	wt   *Worktree
	name string
}

// NewSetupTemp creates a temporary sibling of the setup directory.
func (w *Worktree) NewSetupTemp() (*SetupTemp, error) {
	name, err := MkdirTemp(w.root, SetupDir+".tmp-")
	if err != nil {
		return nil, err
	}
	root, err := OpenDir(w.root, name, false)
	if err != nil {
		_ = w.root.Remove(name)
		return nil, err
	}
	return &SetupTemp{Root: root, Dir: filepath.Join(w.root.Name(), name), wt: w, name: name}, nil
}

// Stash moves the setup directory into the temporary directory as name.
func (t *SetupTemp) Stash(name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	return t.wt.root.Rename(SetupDir, filepath.Join(t.name, name))
}

// Install moves name from the temporary directory to the setup directory.
func (t *SetupTemp) Install(name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	return t.wt.root.Rename(filepath.Join(t.name, name), SetupDir)
}

// Remove closes and deletes the temporary directory.
func (t *SetupTemp) Remove() error {
	return errors.Join(t.Root.Close(), t.wt.root.RemoveAll(t.name))
}

func checkName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsRune(name, filepath.Separator) {
		return fmt.Errorf("invalid name %q", name)
	}
	return nil
}

// OpenDir opens the directory name within root as a new root. name is
// relative; no component of it may be a symlink. With
// create, missing directories are created.
func OpenDir(root *os.Root, name string, create bool) (*os.Root, error) {
	if name == "." {
		return root.OpenRoot(".")
	}
	cur := root
	for _, c := range strings.Split(name, string(filepath.Separator)) {
		next, err := openComponent(cur, c, create)
		if cur != root {
			cur.Close()
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		cur = next
	}
	return cur, nil
}

func openComponent(dir *os.Root, name string, create bool) (*os.Root, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	info, err := dir.Lstat(name)
	if create && errors.Is(err, fs.ErrNotExist) {
		if err := dir.Mkdir(name, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		info, err = dir.Lstat(name)
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", name)
	}
	return dir.OpenRoot(name)
}

// MkdirAll creates the directory name within root, see OpenDir.
func MkdirAll(root *os.Root, name string) error {
	r, err := OpenDir(root, name, true)
	if err != nil {
		return err
	}
	return r.Close()
}

// MkdirTemp creates a new directory with a random name that starts with
// prefix in root and returns its name.
func MkdirTemp(root *os.Root, prefix string) (string, error) {
	for range 10 {
		name := prefix + randomSuffix()
		err := root.Mkdir(name, 0o700)
		if err == nil {
			return name, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return "", fmt.Errorf("cannot create a temporary directory %s* in %s", prefix, root.Name())
}

// CreateFile writes a new file name in root with data and reports whether
// it did. It never replaces what exists at name, a symlink included, and
// never leaves a partial file at name: the data goes to a temporary file
// first, synced to disk, which is then linked to name. Of several
// processes creating name at once, the first one wins.
func CreateFile(root *os.Root, name string, data []byte, perm fs.FileMode) (bool, error) {
	if err := checkName(name); err != nil {
		return false, err
	}
	tmp := name + ".tmp-" + randomSuffix()
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return false, err
	}
	defer root.Remove(tmp)
	_, werr := f.Write(data)
	if werr == nil {
		werr = f.Sync()
	}
	if err := errors.Join(werr, f.Close()); err != nil {
		return false, err
	}
	if err := root.Link(tmp, name); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func randomSuffix() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// TempDir is a temporary directory crannog created in the user's
// temporary directory ($TMPDIR on macOS).
type TempDir struct {
	*os.Root
	// Dir is the directory's absolute path, e.g. to run a command in it.
	Dir string
	// parent is the user's temporary directory, opened once, so Remove
	// deletes in the directory the temporary directory was created in.
	parent *os.Root
	name   string
}

// NewTempDir creates a temporary directory named crannog-<name>-<random>.
func NewTempDir(name string) (*TempDir, error) {
	parent, err := os.OpenRoot(os.TempDir())
	if err != nil {
		return nil, err
	}
	dir, err := MkdirTemp(parent, "crannog-"+name+"-")
	if err != nil {
		parent.Close()
		return nil, err
	}
	root, err := OpenDir(parent, dir, false)
	if err != nil {
		_ = parent.Remove(dir)
		parent.Close()
		return nil, err
	}
	return &TempDir{Root: root, Dir: filepath.Join(parent.Name(), dir), parent: parent, name: dir}, nil
}

// Remove closes and deletes the temporary directory.
func (t *TempDir) Remove() error {
	return errors.Join(t.Root.Close(), t.parent.RemoveAll(t.name), t.parent.Close())
}
