package shell

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJoin(t *testing.T) {
	assert.Equal(t, `claude -p 'say hi'`, Join([]string{"claude", "-p", "say hi"}))
	assert.Equal(t, `'' 'it'\''s' '$HOME' 'a;b' --x=1`, Join([]string{"", "it's", "$HOME", "a;b", "--x=1"}))
}

// The shell receives exactly the original arguments.
func TestJoinRoundTrip(t *testing.T) {
	args := []string{"say hi", "it's", "$HOME", "`id`", "a\nb", "*", "", "ü", `\`, `"`}
	script := `for a in "$@"; do printf '%s\0' "$a"; done`
	out, err := exec.Command("sh", "-c", "set -- "+Join(args)+"; "+script).Output()
	require.NoError(t, err)
	var got []string
	start := 0
	for i, b := range out {
		if b == 0 {
			got = append(got, string(out[start:i]))
			start = i + 1
		}
	}
	assert.Equal(t, args, got)
}

func TestEscape(t *testing.T) {
	assert.Equal(t, "/tmp/a/clipboard.png", Escape("/tmp/a/clipboard.png"))
	assert.Equal(t, `/tmp/a/My\ Screenshot\ \(1\).png`, Escape("/tmp/a/My Screenshot (1).png"))
	assert.Equal(t, `it\'s\ \$HOME\;\*\"\\\&`, Escape(`it's $HOME;*"\&`))
	assert.Equal(t, "Größe-ü.md", Escape("Größe-ü.md"), "characters outside ASCII stay")
	assert.Equal(t, "", Escape(""))
}

// The shell reads an escaped word as the original.
func TestEscapeRoundTrip(t *testing.T) {
	args := []string{"say hi", "it's", "$HOME", "`id`", "*", "ü", `\`, `"`, "a~b", "#x", "!x", "[a]{b}"}
	escaped := make([]string, len(args))
	for i, a := range args {
		escaped[i] = Escape(a)
	}
	script := `for a in "$@"; do printf '%s\0' "$a"; done`
	out, err := exec.Command("sh", "-c", "set -- "+strings.Join(escaped, " ")+"; "+script).Output()
	require.NoError(t, err)
	assert.Equal(t, args, strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00"))
}
