package runtime

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/hettiger/crannog/internal/testfs"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Shortened output of container list --all --format json, container 1.6.1.
const listJSON = `[
  {
    "configuration": {"id": "crannog-0123abcd-main-1a2b3c4d", "image": {"reference": "crannog-abc"}},
    "status": {
      "state": "running",
      "networks": [
        {"network": "crannog-0123abcd-main-1a2b3c4d-net", "ipv4Address": "192.168.66.3/24", "ipv4Gateway": "192.168.66.1", "hostname": "x"}
      ],
      "startedDate": "2026-11-01T10:00:00Z"
    }
  },
  {
    "configuration": {"id": "crannog-0123abcd-main-1a2b3c4d-proxy"},
    "status": {
      "state": "running",
      "networks": [
        {"network": "default", "ipv4Address": "192.168.64.5/24"},
        {"network": "crannog-0123abcd-main-1a2b3c4d-net", "ipv4Address": "192.168.66.2/24"}
      ]
    }
  },
  {
    "configuration": {"id": "other"},
    "status": {"state": "stopped", "networks": []}
  }
]`

func TestParseList(t *testing.T) {
	list, err := parseList([]byte(listJSON))
	require.NoError(t, err)
	require.Len(t, list, 3)
	assert.Equal(t, "crannog-0123abcd-main-1a2b3c4d", list[0].Name)
	assert.Equal(t, StateRunning, list[0].State)
	assert.Equal(t, "192.168.66.2", list[1].IPv4On("crannog-0123abcd-main-1a2b3c4d-net"))
	assert.Equal(t, "192.168.64.5", list[1].IPv4On("default"))
	assert.Equal(t, "", list[2].IPv4On("default"))
	assert.Equal(t, StateStopped, list[2].State)

	_, err = parseList([]byte("not json"))
	assert.Error(t, err)
}

func TestSpecArgs(t *testing.T) {
	s := Spec{
		Name:     "c",
		Image:    "img",
		CPUs:     "4",
		Memory:   "4G",
		Networks: []string{"default", "net"},
		Mounts: []Mount{
			{Source: "c-work", Target: "/work"},
			{Source: "/Users/me/ca", Target: "/etc/crannog", ReadOnly: true},
		},
		Tmpfs: []string{"/etc/crannog/secrets"},
		Env:   []string{"A=1", "B=x y"},
		Args:  []string{"-config", "/etc/iron-proxy/iron-proxy.yaml"},
	}
	assert.Equal(t, []string{
		"--name", "c", "--cpus", "4", "--memory", "4G",
		"--network", "default", "--network", "net",
		"--volume", "c-work:/work", "--volume", "/Users/me/ca:/etc/crannog:ro",
		"--tmpfs", "/etc/crannog/secrets",
		"--env", "A=1", "--env", "B=x y",
		"img", "-config", "/etc/iron-proxy/iron-proxy.yaml",
	}, s.args())

	assert.Equal(t, []string{"--name", "x", "img"}, Spec{Name: "x", Image: "img"}.args())
	assert.Equal(t, []string{"img", "-config", "x"}, Spec{Image: "img", Args: []string{"-config", "x"}}.args())
}

func TestExecArgs(t *testing.T) {
	o := ExecOptions{User: "agent", Workdir: "/work/r", Interactive: true, TTY: true, Env: []string{"A=1"}}
	assert.Equal(t, []string{"--interactive", "--tty", "--user", "agent", "--workdir", "/work/r", "--env", "A=1"}, o.args())
	assert.Empty(t, ExecOptions{}.args())

	assert.Equal(t, []string{"exec", "--user", "root", "c", "sh", "-c", "true"},
		execArgs("c", ExecOptions{User: "root"}, []string{"sh", "-c", "true"}))
}

// fakeCLI puts a container CLI on PATH that runs script.
func fakeCLI(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	testfs.WriteFile(t, testfs.Root(t, dir), "container", "#!/bin/sh\n"+script+"\n", 0o755)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// Tests cannot run the container CLI of the user: a file in the
// repository stands in for it, directly and through a symlink in the
// temporary directory.
func TestTestsCannotRunTheRealCLI(t *testing.T) {
	wd, err := os.Getwd()
	require.NoError(t, err)
	realCLI := filepath.Join(wd, "runtime.go")
	if checkTestCLI(realCLI) == nil {
		t.Skip("the repository is in the temporary directory")
	}
	assert.ErrorContains(t, checkTestCLI(realCLI), "tests must run a fake container CLI")

	root, dir := testfs.TempRoot(t)
	require.NoError(t, root.Symlink(realCLI, "container"))
	assert.ErrorContains(t, checkTestCLI(filepath.Join(dir, "container")), "tests must run a fake container CLI")

	testfs.WriteFile(t, root, "fake", "#!/bin/sh\n", 0o755)
	assert.NoError(t, checkTestCLI(filepath.Join(dir, "fake")))
}

func TestAttachReturnsTheExitCode(t *testing.T) {
	fakeCLI(t, `[ "$*" = "exec --user agent c sh -c true" ] || exit 99; exit 42`)
	code, err := CLI{}.Attach("c", ExecOptions{User: "agent"}, nil, "sh", "-c", "true")
	require.NoError(t, err)
	assert.Equal(t, 42, code)

	fakeCLI(t, "kill -TERM $$")
	code, err = CLI{}.Attach("c", ExecOptions{}, nil, "true")
	require.NoError(t, err)
	assert.Equal(t, 143, code)

	fakeCLI(t, "exit 0")
	code, err = CLI{}.Attach("c", ExecOptions{}, nil, "true")
	require.NoError(t, err)
	assert.Equal(t, 0, code)

	t.Setenv("PATH", t.TempDir())
	_, err = CLI{}.Attach("c", ExecOptions{}, nil, "true")
	assert.Error(t, err)
	assert.Error(t, CheckCLI())
}

// A CLI with a path runs that container CLI without looking at PATH, as
// apps started from the Dock have a short PATH.
func TestCLIWithPath(t *testing.T) {
	dir := t.TempDir()
	testfs.WriteFile(t, testfs.Root(t, dir), "container", "#!/bin/sh\nexit 42\n", 0o755)
	t.Setenv("PATH", t.TempDir())
	code, err := CLI{Path: filepath.Join(dir, "container")}.Attach("c", ExecOptions{}, nil, "true")
	require.NoError(t, err)
	assert.Equal(t, 42, code)
	_, err = LookPathCLI()
	assert.ErrorContains(t, err, "not in PATH")
}

// A detached command runs in the background with the files it was given:
// Detach returns before the command ends. The command is in a process
// session of its own and has nothing of this process's standard input and
// outputs.
func TestDetachDoesNotWait(t *testing.T) {
	root, dir := testfs.TempRoot(t)
	t.Setenv("DETACH_DIR", dir)
	// The fake says who it is and writes to its outputs, waits until the
	// test lets it go, then writes its arguments and what it reads from
	// the file it inherited and from its standard input.
	fakeCLI(t, `cd "$DETACH_DIR" || exit 1
echo $$ >pid.tmp && mv pid.tmp pid
echo written to stdout
echo written to stderr >&2
i=0
while [ ! -e go ] && [ $i -lt 100 ]; do sleep 0.1; i=$((i + 1)); done
[ -e go ] || exit 1
{ echo "$*"; cat <&3; cat; } >out.tmp
mv out.tmp out`)
	testfs.WriteFile(t, root, "session", "the session file\n", 0o644)
	file, err := root.Open("session")
	require.NoError(t, err)

	// Standard input and outputs a detached command must not get.
	testfs.WriteFile(t, root, "stdin", "typed in the terminal\n", 0o644)
	stdin, err := root.Open("stdin")
	require.NoError(t, err)
	defer stdin.Close()
	output, err := root.Create("output")
	require.NoError(t, err)
	defer output.Close()
	oldIn, oldOut, oldErr := os.Stdin, os.Stdout, os.Stderr
	os.Stdin, os.Stdout, os.Stderr = stdin, output, output
	err = CLI{}.Detach("c", ExecOptions{User: "agent"}, []*os.File{file}, "sh", "-c", "true")
	os.Stdin, os.Stdout, os.Stderr = oldIn, oldOut, oldErr
	require.NoError(t, err)
	require.NoError(t, file.Close())

	require.Eventually(t, func() bool { return testfs.Exists(t, root, "pid") }, 10*time.Second, 20*time.Millisecond)
	assert.False(t, testfs.Exists(t, root, "out"), "the command still runs")
	pid, err := strconv.Atoi(strings.TrimSpace(testfs.ReadFile(t, root, "pid")))
	require.NoError(t, err)
	// The leader of a new process session leads its process group too;
	// without one the command would be in the group of this test.
	group, err := syscall.Getpgid(pid)
	require.NoError(t, err)
	assert.Equal(t, pid, group, "the command is not in the process session of this process")

	testfs.WriteFile(t, root, "go", "", 0o644)
	require.Eventually(t, func() bool { return testfs.Exists(t, root, "out") }, 10*time.Second, 20*time.Millisecond)
	assert.Equal(t, "exec --user agent c sh -c true\nthe session file\n", testfs.ReadFile(t, root, "out"),
		"the arguments, the inherited file and an empty standard input")
	assert.Empty(t, testfs.ReadFile(t, root, "output"), "its output is discarded")

	t.Setenv("PATH", t.TempDir())
	assert.Error(t, CLI{}.Detach("c", ExecOptions{}, nil, "true"))
}

func TestCleanStderr(t *testing.T) {
	assert.Equal(t, "Error: not found; hint", cleanStderr("[0/6] [0s]\nError: not found\n\n hint \n"))
}

func TestBoundedCommandsCancelBlockedProcess(t *testing.T) {
	// exec keeps sleep in the CLI process, so cancellation must reap it.
	fakeCLI(t, "echo 'probe started' >&2\nexec sleep 30")
	commands := map[string]func(context.Context) error{
		"exec": func(ctx context.Context) error {
			_, err := (CLI{}).Exec(ctx, "test", ExecOptions{}, "true")
			return err
		},
		"list": func(ctx context.Context) error {
			_, err := (CLI{}).List(ctx, "test")
			return err
		},
		"network list": func(ctx context.Context) error {
			_, err := (CLI{}).Networks(ctx)
			return err
		},
		"network create": func(ctx context.Context) error {
			return (CLI{}).CreateNetwork(ctx, "test", netip.MustParsePrefix("10.231.0.0/29"))
		},
		"network delete": func(ctx context.Context) error {
			return (CLI{}).DeleteNetwork(ctx, "test")
		},
	}
	for name, run := range commands {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			started := time.Now()
			err := run(ctx)
			require.ErrorIs(t, err, context.DeadlineExceeded)
			require.ErrorContains(t, err, "probe started")
			assert.Less(t, time.Since(started), 5*time.Second)
		})
	}
}

// Shortened output of container network list --format json, container
// 1.7.1: the encoding of its NetworkResource, as network inspect prints it.
const networksJSON = `[
  {
    "id": "default",
    "configuration": {"name": "default", "mode": "nat", "labels": {"com.apple.container.resource.role": "builtin"}},
    "status": {"ipv4Subnet": "192.168.64.0/24", "ipv4Gateway": "192.168.64.1"}
  },
  {
    "id": "crannog-0123abcd-main-1a2b3c4d-net",
    "configuration": {"name": "crannog-0123abcd-main-1a2b3c4d-net", "mode": "hostOnly"},
    "status": {"ipv4Subnet": "10.231.0.0/29", "ipv4Gateway": "10.231.0.1", "ipv6Subnet": "fd89:da72:8d9f:1799::/64"}
  },
  {
    "id": "starting",
    "configuration": {"name": "starting"},
    "status": {}
  }
]`

func TestParseNetworks(t *testing.T) {
	networks, err := parseNetworks([]byte(networksJSON))
	require.NoError(t, err)
	assert.Equal(t, []Network{
		{Name: "default", IPv4Subnet: netip.MustParsePrefix("192.168.64.0/24")},
		{Name: "crannog-0123abcd-main-1a2b3c4d-net", IPv4Subnet: netip.MustParsePrefix("10.231.0.0/29")},
		{Name: "starting"},
	}, networks)

	_, err = parseNetworks([]byte("not json"))
	assert.Error(t, err)
	_, err = parseNetworks([]byte(`[{"id": "x", "status": {"ipv4Subnet": "nonsense"}}]`))
	assert.ErrorContains(t, err, "subnet of network x")
}

func TestNetworkCommands(t *testing.T) {
	ctx := context.Background()
	fakeCLI(t, `[ "$*" = "network list --format json" ] || exit 99; echo '[{"id": "n", "status": {"ipv4Subnet": "10.231.0.8/29"}}]'`)
	networks, err := CLI{}.Networks(ctx)
	require.NoError(t, err)
	assert.Equal(t, []Network{{Name: "n", IPv4Subnet: netip.MustParsePrefix("10.231.0.8/29")}}, networks)

	fakeCLI(t, `[ "$*" = "network create --internal --subnet 10.231.0.8/29 n" ] || exit 99`)
	assert.NoError(t, CLI{}.CreateNetwork(ctx, "n", netip.MustParsePrefix("10.231.0.8/29")))

	fakeCLI(t, `[ "$*" = "network delete n" ] || exit 99`)
	assert.NoError(t, CLI{}.DeleteNetwork(ctx, "n"))

	fakeCLI(t, `echo 'Error: IPv4 subnet 10.231.0.8/29 overlaps an existing network' >&2; exit 1`)
	err = CLI{}.CreateNetwork(ctx, "n", netip.MustParsePrefix("10.231.0.8/29"))
	assert.ErrorContains(t, err, "overlaps an existing network")
}
