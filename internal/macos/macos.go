// Package macos runs crannog-macos, crannog's way into the frameworks of
// macOS (ADR 0038), and defines what it prints. It is the one place
// crannog starts crannog-macos (ADR 0031).
package macos

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hettiger/crannog/internal/hostfs"
)

// Program is the name of the binary, installed next to crannog.
const Program = "crannog-macos"

// program is the path of crannog-macos, empty for the one next to the
// running binary. Tests replace it with a fake.
var program = ""

// Pasteboard is what is on the clipboard for crannog paste: the paths of
// the files copied in the Finder, or else an image as PNG, or neither.
type Pasteboard struct {
	Files []string
	PNG   []byte
}

// The kinds of Pasteboard, the first line crannog-macos prints.
const (
	kindFiles = "files"
	kindPNG   = "png"
	kindNone  = "none"
)

// WritePasteboard writes p as crannog-macos pasteboard read prints it: a
// line with its kind, then each path ended by NUL, or the PNG as it is.
func WritePasteboard(w io.Writer, p Pasteboard) error {
	var b bytes.Buffer
	switch {
	case len(p.Files) > 0 && len(p.PNG) > 0:
		return errors.New("the pasteboard holds files or an image, not both")
	case len(p.Files) > 0:
		b.WriteString(kindFiles + "\n")
		for _, f := range p.Files {
			if f == "" || strings.ContainsRune(f, 0) {
				return fmt.Errorf("invalid path %q", f)
			}
			b.WriteString(f + "\x00")
		}
	case len(p.PNG) > 0:
		b.WriteString(kindPNG + "\n")
		b.Write(p.PNG)
	default:
		b.WriteString(kindNone + "\n")
	}
	_, err := w.Write(b.Bytes())
	return err
}

// parsePasteboard reads what WritePasteboard wrote.
func parsePasteboard(out []byte) (Pasteboard, error) {
	kind, rest, ok := bytes.Cut(out, []byte("\n"))
	if !ok {
		return Pasteboard{}, errors.New("unexpected output of crannog-macos")
	}
	switch string(kind) {
	case kindFiles:
		if len(rest) == 0 || rest[len(rest)-1] != 0 {
			return Pasteboard{}, errors.New("unexpected list of files from crannog-macos")
		}
		var p Pasteboard
		for _, f := range strings.Split(string(rest[:len(rest)-1]), "\x00") {
			if f == "" {
				return Pasteboard{}, errors.New("unexpected list of files from crannog-macos")
			}
			p.Files = append(p.Files, f)
		}
		return p, nil
	case kindPNG:
		if len(rest) == 0 {
			return Pasteboard{}, errors.New("empty image from crannog-macos")
		}
		return Pasteboard{PNG: rest}, nil
	case kindNone:
		if len(rest) > 0 {
			return Pasteboard{}, errors.New("unexpected output of crannog-macos")
		}
		return Pasteboard{}, nil
	}
	return Pasteboard{}, fmt.Errorf("unexpected output of crannog-macos: %q", kind)
}

// Client runs crannog-macos.
type Client struct{}

// ReadPasteboard reads the clipboard with crannog-macos pasteboard read.
func (Client) ReadPasteboard(ctx context.Context) (Pasteboard, error) {
	out, err := run(ctx, "pasteboard", "read")
	if err != nil {
		return Pasteboard{}, fmt.Errorf("cannot read the clipboard: %w", err)
	}
	return parsePasteboard(out)
}

// run runs crannog-macos with args and returns its stdout. In tests only
// a fake below the temporary directory runs.
func run(ctx context.Context, args ...string) ([]byte, error) {
	p, err := path()
	if err != nil {
		return nil, err
	}
	if testing.Testing() {
		ok, err := hostfs.BelowTestTempDir(p)
		if err != nil {
			return nil, missing(p, err)
		}
		if !ok {
			return nil, fmt.Errorf("tests must run a fake %s in a temporary directory, not %s", Program, p)
		}
	}
	cmd := exec.CommandContext(ctx, p, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return nil, missing(p, err)
	}
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		msg = strings.TrimPrefix(msg, Program+": ")
		if msg == "" {
			msg = err.Error()
		}
		return nil, errors.New(msg)
	}
	return out, nil
}

// missing explains an error starting crannog-macos that is not there.
func missing(p string, err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s is missing: install crannog again with install.sh, which needs the Xcode Command Line Tools (xcode-select --install)", p)
	}
	return err
}

// path returns the path of crannog-macos: next to the running binary,
// with crannog's symlink in /usr/local/bin resolved.
func path() (string, error) {
	if program != "" {
		return program, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(exe), Program), nil
}
