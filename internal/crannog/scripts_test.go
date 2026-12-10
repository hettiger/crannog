package crannog

import (
	archivetar "archive/tar"
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/testfs"
	"github.com/hettiger/crannog/internal/testgit"
)

// The scripts crannog runs in a crannog, run against a local repository.

// runScript runs a script with sh and returns its output. It fails the
// test if the script fails.
func runScript(t *testing.T, script string, args ...string) string {
	out, err := exec.Command("sh", append([]string{"-c", script, "sh"}, args...)...).CombinedOutput()
	require.NoError(t, err, string(out))
	return string(out)
}

func TestAuthorScript(t *testing.T) {
	dir := testgit.Init(t)
	runScript(t, authorScript, dir, "set", "Ada 'Lovelace'", "set", "ada@example.com")
	assert.Equal(t, "Ada 'Lovelace'", testgit.Git(t, dir, "config", "user.name"))
	assert.Equal(t, "ada@example.com", testgit.Git(t, dir, "config", "user.email"))

	runScript(t, authorScript, dir, "unset", "", "set", "new@example.com")
	_, err := testgit.Try(t, dir, "config", "user.name")
	assert.Error(t, err, "removed")
	assert.Equal(t, "new@example.com", testgit.Git(t, dir, "config", "user.email"))

	runScript(t, authorScript, dir, "unset", "", "unset", "")
}

// sshScript returns an SSH script that works in dir instead of
// sshDirInCrannog.
func sshScript(script, dir string) string {
	return strings.ReplaceAll(script, sshDirInCrannog, dir)
}

// tryScript runs a script with sh in env, with stdin as its input, and
// returns its output and error.
func tryScript(t *testing.T, script, stdin string, env []string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("sh", append([]string{"-c", script, "sh"}, args...)...)
	cmd.Env = env
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestSSHKeysScript(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ssh")
	out, err := tryScript(t, sshScript(sshKeysScript, dir), "KEY\n", []string{"PATH=" + os.Getenv("PATH")}, "ssh-ed25519 AAAA")
	require.NoError(t, err, out)
	r := testfs.Root(t, dir)
	assert.Equal(t, "KEY\n", testfs.ReadFile(t, r, hostKeyFile))
	assert.Equal(t, "ssh-ed25519 AAAA\n", testfs.ReadFile(t, r, "authorized_keys"))
	for _, name := range []string{".", hostKeyFile, "authorized_keys"} {
		info, err := r.Stat(name)
		require.NoError(t, err)
		want := fs.FileMode(0o600)
		if name == "." {
			want = 0o700
		}
		assert.Equal(t, want, info.Mode().Perm(), name)
	}
	entries, err := fs.ReadDir(r.FS(), ".")
	require.NoError(t, err)
	assert.Len(t, entries, 2, "no temporary files are left")
}

// The sessions of sshd get the crannog's environment, except what sshd
// sets itself and values an SSH config cannot hold.
func TestSSHDConfigScript(t *testing.T) {
	out, err := tryScript(t, sshdConfigScript, "", []string{
		"PATH=" + os.Getenv("PATH"),
		"HTTPS_PROXY=http://crannog-proxy:8080",
		"WITH_SPACE=a b",
		"HOME=/home/agent",
		"SSH_AUTH_SOCK=/tmp/agent",
		"QUOTE=a\"b",
		"BACKSLASH=a\\b",
		"MULTILINE=a\nb",
	})
	require.NoError(t, err, out)
	assert.Contains(t, out, "HostKey "+sshDirInCrannog+"/"+hostKeyFile+"\n")
	assert.Contains(t, out, "AuthorizedKeysFile "+sshDirInCrannog+"/authorized_keys\n")
	var setEnv string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "SetEnv ") {
			require.Empty(t, setEnv, "one SetEnv line")
			setEnv = line
		}
	}
	for _, want := range []string{`"HTTPS_PROXY=http://crannog-proxy:8080"`, `"WITH_SPACE=a b"`, `"PATH=` + os.Getenv("PATH") + `"`} {
		assert.Contains(t, setEnv, want)
	}
	for _, unwanted := range []string{"HOME", "SSH_AUTH_SOCK", "QUOTE", "BACKSLASH", "MULTILINE"} {
		assert.NotContains(t, setEnv, unwanted)
	}
}

// fakeSSHD puts an sshd on PATH that prints its arguments and config.
func fakeSSHD(t *testing.T) string {
	bin := t.TempDir()
	testfs.WriteFile(t, testfs.Root(t, bin), "sshd", "#!/bin/sh\necho \"args: $*\"\ncat \"$3\"\n", 0o755)
	return bin + string(os.PathListSeparator) + os.Getenv("PATH")
}

func TestSSHDScript(t *testing.T) {
	dir := t.TempDir()
	script := sshScript(sshdScript, dir)
	env := []string{"PATH=" + fakeSSHD(t), "HTTPS_PROXY=http://crannog-proxy:8080"}

	out, err := tryScript(t, script, "", env)
	assert.Error(t, err)
	assert.Contains(t, out, "SSH is not prepared in this crannog; crannog checkout prepares it")

	testfs.WriteFile(t, testfs.Root(t, dir), hostKeyFile, "KEY\n", 0o600)
	out, err = tryScript(t, script, "", env)
	require.NoError(t, err, out)
	assert.True(t, strings.HasPrefix(out, "args: -i -f "+dir+"/sshd_config\n"), out)
	assert.Contains(t, out, "HostKey "+dir+"/"+hostKeyFile+"\n")
	assert.Contains(t, out, `"HTTPS_PROXY=http://crannog-proxy:8080"`)
	entries, err := fs.ReadDir(testfs.Root(t, dir).FS(), ".")
	require.NoError(t, err)
	assert.Len(t, entries, 2, "the key and the config, no temporary file")
}

func TestSSHDScriptWithoutSSHD(t *testing.T) {
	if _, err := tryScript(t, "[ -x /usr/sbin/sshd ]", "", nil); err == nil {
		t.Skip("this host has /usr/sbin/sshd")
	}
	out, err := tryScript(t, sshScript(sshdScript, t.TempDir()), "", []string{"PATH=/nonexistent"})
	assert.Error(t, err)
	assert.Contains(t, out, "this crannog has no sshd; its image needs OpenSSH's server")
}

// Over SSH, the agent's shell runs crannog ssh's command in the repository
// with exactly its arguments, in the login shell.
func TestSSHCommand(t *testing.T) {
	tmp := t.TempDir()
	require.NoError(t, testfs.Root(t, tmp).Mkdir("my repo", 0o700))
	dir := filepath.Join(tmp, "my repo")
	testfs.WriteFile(t, testfs.Root(t, dir), "in-repo", "", 0o600)
	env := []string{"PATH=" + os.Getenv("PATH"), "SHELL=/bin/sh", "HOME=" + t.TempDir()}
	out, err := tryScript(t, sshCommand(dir, []string{"sh", "-c", `ls; printf '[%s]' "$@"`, "sh", "say 'hi'", "$HOME", ""}), "", env)
	require.NoError(t, err, out)
	assert.Equal(t, "in-repo\n[say 'hi'][$HOME][]", out)

	out, err = tryScript(t, sshCommand(dir, nil), "ls\n", env)
	require.NoError(t, err, out)
	assert.Equal(t, "in-repo\n", out, "a login shell in dir, reading stdin")
}

func TestSecretScripts(t *testing.T) {
	dir := t.TempDir()
	write := func(name, value string) {
		t.Helper()
		out, err := tryScript(t, writeSecretScript, value, []string{"PATH=" + os.Getenv("PATH")}, dir, name)
		require.NoError(t, err, out)
	}
	write("github-token", "v1 with spaces\n")
	write("npm-token", "n")
	write("github-token", "v2")
	r := testfs.Root(t, dir)
	assert.Equal(t, "v2", testfs.ReadFile(t, r, "github-token"), "replaced, exactly as given")
	info, err := r.Stat("npm-token")
	require.NoError(t, err)
	assert.Equal(t, fs.FileMode(0o600), info.Mode().Perm(), "readable by the proxy's user only")

	testfs.WriteFile(t, r, ".stale.tmp", "x", 0o600)
	testfs.WriteFile(t, r, "old", "x", 0o600)
	runScript(t, pruneSecretsScript, dir, "github-token", "missing")
	entries, err := fs.ReadDir(r.FS(), ".")
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	assert.Equal(t, []string{"github-token"}, names, "only the named secrets stay")

	runScript(t, pruneSecretsScript, dir)
	entries, err = fs.ReadDir(r.FS(), ".")
	require.NoError(t, err)
	assert.Empty(t, entries)
}

// pasteArchive returns a tar archive with a file in a folder, a symlink
// and an image. The symlink has the mode ln gives it on macOS: bsdtar
// applies it, and macOS refuses to read a link without read permission.
func pasteArchive(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	w := archivetar.NewWriter(&b)
	for _, h := range []*archivetar.Header{
		{Name: "./examples/", Typeflag: archivetar.TypeDir, Mode: 0o755},
		{Name: "./examples/a b.md", Typeflag: archivetar.TypeReg, Mode: 0o644, Size: 5},
		{Name: "./examples/link", Typeflag: archivetar.TypeSymlink, Linkname: "/Users/a/secret", Mode: 0o755},
		{Name: "./clipboard.png", Typeflag: archivetar.TypeReg, Mode: 0o644, Size: 3},
	} {
		require.NoError(t, w.WriteHeader(h))
		if h.Size > 0 {
			_, err := w.Write([]byte("hello"[:h.Size]))
			require.NoError(t, err)
		}
	}
	require.NoError(t, w.Close())
	return b.Bytes()
}

// The paste script unpacks into the paste's new directory.
func TestPasteScript(t *testing.T) {
	base := filepath.Join(t.TempDir(), "crannog-paste")
	archive := string(pasteArchive(t))
	env := []string{"PATH=" + os.Getenv("PATH")}
	out, err := tryScript(t, pasteScript, archive, env, base+"/a")
	require.NoError(t, err, out)
	assert.Empty(t, out)
	r := testfs.Root(t, base)
	assert.Equal(t, "hello", testfs.ReadFile(t, r, "a/examples/a b.md"))
	assert.Equal(t, "hel", testfs.ReadFile(t, r, "a/clipboard.png"))
	link, err := r.Readlink("a/examples/link")
	require.NoError(t, err)
	assert.Equal(t, "/Users/a/secret", link, "a symlink stays a symlink")

	out, err = tryScript(t, pasteScript, archive, env, base+"/a")
	assert.Error(t, err, "a paste never unpacks into an existing directory")
	assert.Contains(t, out, "File exists")
}

func TestPasteScriptWithoutTar(t *testing.T) {
	out, err := tryScript(t, pasteScript, "", []string{"PATH=" + t.TempDir()}, t.TempDir()+"/a")
	assert.Error(t, err)
	assert.Equal(t, "the crannog's image has no tar\n", out)
}
