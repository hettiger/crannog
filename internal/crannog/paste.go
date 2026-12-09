package crannog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/hettiger/crannog/internal/hostfs"
	"github.com/hettiger/crannog/internal/macos"
	"github.com/hettiger/crannog/internal/runtime"
	"github.com/hettiger/crannog/internal/session"
	"github.com/hettiger/crannog/internal/shell"
	"github.com/hettiger/crannog/internal/tar"
	"github.com/hettiger/crannog/internal/ui"
)

// PasteboardReader reads the Mac's clipboard for crannog paste (package
// macos).
type PasteboardReader interface {
	ReadPasteboard(ctx context.Context) (macos.Pasteboard, error)
}

// Packer packs the files crannog paste copies into a crannog (package
// tar).
type Packer interface {
	Pack(ctx context.Context, items []tar.Item, w io.Writer) error
}

const (
	// pasteDir is the directory in a crannog that holds a directory per
	// paste (ADR 0037).
	pasteDir = "/tmp/crannog-paste"
	// pastedImage is the name of an image from the clipboard.
	pastedImage = "clipboard.png"
	// pasteStamp formats the name of a paste's directory.
	pasteStamp = "2006-01-02-150405"
)

// pasteScript unpacks the archive on stdin into a new directory for the
// paste, $1/$2 or, if that exists, $1/$2-2 and so on, and prints it.
const pasteScript = `command -v tar >/dev/null 2>&1 || { echo "the crannog's image has no tar" >&2; exit 1; }
mkdir -p "$1" || exit 1
dir=$1/$2 n=1
while [ -e "$dir" ] || [ -L "$dir" ]; do n=$((n + 1)); dir=$1/$2-$n; done
mkdir "$dir" && cd "$dir" && tar -x -f - && printf '%s\n' "$dir"`

// Pasted is what crannog paste copied into a crannog.
type Pasted struct {
	// Paths are the paths of the items in the crannog.
	Paths []string
}

// Text returns the paths as a terminal inserts dropped files: escaped
// with backslashes and separated by spaces.
func (p Pasted) Text() string {
	escaped := make([]string, len(p.Paths))
	for i, s := range p.Paths {
		escaped[i] = shell.Escape(s)
	}
	return strings.Join(escaped, " ")
}

// Paste copies the files on the Mac's clipboard, or else its image, into
// the running crannog of a start branch, into a new directory below
// pasteDir (the paste causeway, ADR 0037). It never starts a crannog.
func (m *Manager) Paste(branchArg string) (Pasted, error) {
	t, err := m.crannogOf(branchArg)
	if err != nil {
		return Pasted{}, err
	}
	p, err := m.Pasteboard.ReadPasteboard(context.Background())
	if err != nil {
		return Pasted{}, err
	}
	items, err := pasteItems(p)
	if err != nil {
		return Pasted{}, err
	}
	// A crannog without a session is stopped first, as by every command
	// that repairs (ADR 0019).
	if err := m.SelfRepair(); err != nil {
		return Pasted{}, err
	}
	lock, err := t.dir.lockExisting(m.waiting(t))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, session.ErrReplaced) {
		return Pasted{}, fmt.Errorf("there is no crannog for %s", t.branch)
	}
	if err != nil {
		return Pasted{}, err
	}
	defer lock.Unlock()
	st, err := m.status(t.names)
	if err != nil {
		return Pasted{}, err
	}
	if !st.running() {
		return Pasted{}, fmt.Errorf("the crannog of %s is not running; crannog checkout starts it", t.branch)
	}
	what := plural(len(items), "item", "items")
	if p.PNG != nil {
		what = "the image"
	}
	var dir string
	err = m.UI.Step("Pasting "+what+" into the crannog of "+ui.Branch(t.branch), "Pasted "+what+" into the crannog of "+ui.Branch(t.branch), func(ctx context.Context) error {
		var err error
		dir, err = m.paste(ctx, t, items, p.PNG)
		return err
	})
	if err != nil {
		return Pasted{}, err
	}
	var pasted Pasted
	for _, it := range items {
		pasted.Paths = append(pasted.Paths, path.Join(dir, it.Name))
	}
	return pasted, nil
}

// pasteItems returns what to pack from the clipboard: its files, or else
// its image, as an item without a directory yet.
func pasteItems(p macos.Pasteboard) ([]tar.Item, error) {
	if p.PNG != nil {
		return []tar.Item{{Name: pastedImage}}, nil
	}
	if len(p.Files) == 0 {
		return nil, errors.New("the clipboard has neither files nor an image")
	}
	var items []tar.Item
	seen := map[string]bool{}
	for _, f := range p.Files {
		if !filepath.IsAbs(f) {
			return nil, fmt.Errorf("cannot paste %q: not an absolute path", f)
		}
		clean := filepath.Clean(f)
		name := filepath.Base(clean)
		if clean == string(filepath.Separator) {
			return nil, fmt.Errorf("cannot paste %q", f)
		}
		if strings.ContainsFunc(name, unicode.IsControl) {
			return nil, fmt.Errorf("cannot paste %q: its name has a control character", f)
		}
		if seen[name] {
			return nil, fmt.Errorf("cannot paste two items named %q", name)
		}
		seen[name] = true
		items = append(items, tar.Item{Dir: filepath.Dir(clean), Name: name})
	}
	return items, nil
}

// paste packs the items in a temporary directory, with png as the image
// if there is one, and unpacks them in the crannog as the agent user. It
// returns the paste's directory in the crannog. Packing first leaves the
// crannog untouched if it fails.
func (m *Manager) paste(ctx context.Context, t *target, items []tar.Item, png []byte) (string, error) {
	tmp, err := hostfs.NewTempDir("paste")
	if err != nil {
		return "", err
	}
	defer tmp.Remove()
	if png != nil {
		if err := tmp.WriteFile(pastedImage, png, 0o644); err != nil {
			return "", err
		}
		items = []tar.Item{{Dir: tmp.Dir, Name: pastedImage}}
	}
	archive, err := tmp.Create("paste.tar")
	if err != nil {
		return "", err
	}
	defer archive.Close()
	if err := m.Packer.Pack(ctx, items, archive); err != nil {
		return "", err
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	// Without a timeout: a large folder takes its time.
	stamp := time.Now().Format(pasteStamp)
	out, err := m.Runtime.Exec(ctx, t.names.Container, runtime.ExecOptions{User: AgentUser, Stdin: archive}, "sh", "-c", pasteScript, "sh", pasteDir, stamp)
	var rerr *runtime.Error
	if errors.As(err, &rerr) && rerr.Stderr != "" {
		return "", fmt.Errorf("cannot unpack in the crannog: %s", rerr.Stderr)
	}
	if err != nil {
		return "", err
	}
	dir := strings.TrimSuffix(string(out), "\n")
	if !strings.HasPrefix(dir, pasteDir+"/"+stamp) || strings.ContainsAny(dir, "\n\x00") {
		return "", fmt.Errorf("unexpected directory of the paste in the crannog: %q", dir)
	}
	return dir, nil
}
