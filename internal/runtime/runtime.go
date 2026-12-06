// Package runtime calls Apple Containers' container CLI (ADR 0008). It is
// the only place that starts it: callers name containers, images, mounts
// and the commands to run in a container, never arguments of the CLI
// itself (ADR 0031).
package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"testing"

	"github.com/hettiger/crannog/internal/hostfs"
)

// Container states as reported by container list.
const (
	StateRunning = "running"
	StateStopped = "stopped"
)

// Container is a container as reported by container list.
type Container struct {
	Name     string
	State    string
	Networks []Attachment
}

// Attachment is a container's interface on a network.
type Attachment struct {
	Network string
	// IPv4 is the address without prefix length.
	IPv4 string
}

// IPv4On returns the container's address on a network, or "".
func (c Container) IPv4On(network string) string {
	for _, a := range c.Networks {
		if a.Network == network {
			return a.IPv4
		}
	}
	return ""
}

// Network is a network as reported by network list.
type Network struct {
	Name string
	// IPv4Subnet is the network's subnet; zero if the runtime reports
	// none.
	IPv4Subnet netip.Prefix
}

// Mount is a bind mount or a named volume.
type Mount struct {
	Source   string
	Target   string
	ReadOnly bool
}

// Spec describes a container to create.
type Spec struct {
	Name     string
	Image    string
	CPUs     string
	Memory   string
	Networks []string
	Mounts   []Mount
	// Tmpfs are paths in the container with a file system in memory:
	// what is written there never reaches the host's disk.
	Tmpfs []string
	Env   []string
	// Args are passed to the image's entrypoint.
	Args []string
}

// args returns the options and arguments of container create or run.
func (s Spec) args() []string {
	var a []string
	if s.Name != "" {
		a = append(a, "--name", s.Name)
	}
	if s.CPUs != "" {
		a = append(a, "--cpus", s.CPUs)
	}
	if s.Memory != "" {
		a = append(a, "--memory", s.Memory)
	}
	for _, n := range s.Networks {
		a = append(a, "--network", n)
	}
	for _, m := range s.Mounts {
		v := m.Source + ":" + m.Target
		if m.ReadOnly {
			v += ":ro"
		}
		a = append(a, "--volume", v)
	}
	for _, t := range s.Tmpfs {
		a = append(a, "--tmpfs", t)
	}
	for _, e := range s.Env {
		a = append(a, "--env", e)
	}
	a = append(a, s.Image)
	return append(a, s.Args...)
}

// ExecOptions configure container exec.
type ExecOptions struct {
	User        string
	Workdir     string
	Interactive bool
	TTY         bool
	Env         []string
	// Stdin is passed to the command by Exec, which then implies
	// Interactive.
	Stdin io.Reader
}

func (o ExecOptions) args() []string {
	var a []string
	if o.Interactive || o.Stdin != nil {
		a = append(a, "--interactive")
	}
	if o.TTY {
		a = append(a, "--tty")
	}
	if o.User != "" {
		a = append(a, "--user", o.User)
	}
	if o.Workdir != "" {
		a = append(a, "--workdir", o.Workdir)
	}
	for _, e := range o.Env {
		a = append(a, "--env", e)
	}
	return a
}

// Runtime is the container runtime crannog uses. CLI implements it; tests
// use fakes.
type Runtime interface {
	// List returns all containers, running or not, whose names start with
	// prefix.
	List(ctx context.Context, prefix string) ([]Container, error)
	ImageExists(name string) (bool, error)
	Build(tag, contextDir string) error
	Pull(ref string) error
	// Networks returns all networks.
	Networks(ctx context.Context) ([]Network, error)
	// Volumes returns the names of all volumes.
	Volumes(ctx context.Context) ([]string, error)
	// CreateNetwork creates an internal network, which reaches the host
	// but not the outside, with the given IPv4 subnet. The runtime
	// refuses a subnet that overlaps another network's.
	CreateNetwork(ctx context.Context, name string, subnet netip.Prefix) error
	DeleteNetwork(ctx context.Context, name string) error
	CreateVolume(name string) error
	DeleteVolume(name string) error
	// Create creates a container without starting it.
	Create(s Spec) error
	Start(name string) error
	Stop(names ...string) error
	// Delete removes containers, running or not.
	Delete(names ...string) error
	// Exec runs a command in a running container and returns its stdout.
	Exec(ctx context.Context, name string, o ExecOptions, args ...string) ([]byte, error)
	// Attach runs a command in a running container on the standard input
	// and outputs of this process, as a session does, and returns its exit
	// code; a command ended by a signal gives 128 plus the signal. The
	// files stay open in the process that runs the command. Requests to
	// terminate this process are passed on; an interrupt is not, the
	// terminal sends it to the command itself.
	Attach(name string, o ExecOptions, files []*os.File, args ...string) (int, error)
	// Detach starts a command in a running container in the background, as
	// a detached session does, and returns without waiting for it. The
	// command has no terminal and no input, and its output is discarded.
	// It keeps running when this process ends and when the terminal of
	// this process closes. The files stay open in the process that runs
	// the command.
	Detach(name string, o ExecOptions, files []*os.File, args ...string) error
}

// cli is the name of the container CLI.
const cli = "container"

// CheckCLI fails if the container CLI is not installed.
func CheckCLI() error {
	_, err := CLI{}.path()
	return err
}

// LookPathCLI returns the path of the container CLI in PATH. It is
// absolute: exec.LookPath does not return results from relative
// directories in PATH.
func LookPathCLI() (string, error) {
	p, err := exec.LookPath(cli)
	if err != nil {
		return "", errors.New("the container CLI of Apple Containers is not in PATH (https://github.com/apple/container)")
	}
	return p, nil
}

// path returns the path of the container CLI to run: c.Path, or the one
// in PATH.
func (c CLI) path() (string, error) {
	p := c.Path
	if p == "" {
		var err error
		if p, err = LookPathCLI(); err != nil {
			return "", err
		}
	}
	if testing.Testing() {
		if err := checkTestCLI(p); err != nil {
			return "", err
		}
	}
	return p, nil
}

// checkTestCLI fails unless the container CLI at p is below the temporary
// directory, with symlinks resolved. Tests must run a fake: Seatbelt does
// not confine the runtime's daemon, so the real CLI would act on the
// user's containers, images and volumes (ADR 0031).
func checkTestCLI(p string) error {
	ok, err := hostfs.BelowTestTempDir(p)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("tests must run a fake container CLI in a temporary directory, not %s", p)
	}
	return nil
}

// CLI runs the container CLI. Output of long-running commands (build,
// pull) goes to Progress.
type CLI struct {
	Progress io.Writer
	// Path is the container CLI to run; empty runs the one in PATH. Apps
	// started from the Dock have a short PATH without it.
	Path string
}

// Error is a failed container command.
type Error struct {
	Args   []string
	Stderr string
	Err    error
}

func (e *Error) Error() string {
	msg := fmt.Sprintf("container %s: %v", strings.Join(e.Args, " "), e.Err)
	if e.Stderr != "" {
		msg += ": " + e.Stderr
	}
	return msg
}

func (e *Error) Unwrap() error { return e.Err }

// exitCode returns the exit code of a failed command, or -1.
func exitCode(err error) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}

func (c CLI) progress() io.Writer {
	if c.Progress == nil {
		return os.Stderr
	}
	return c.Progress
}

func (c CLI) run(args ...string) ([]byte, error) {
	return c.runContext(context.Background(), args...)
}

func (c CLI) runContext(ctx context.Context, args ...string) ([]byte, error) {
	return c.runInput(ctx, nil, args...)
}

func (c CLI) runInput(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	path, err := c.path()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = stdin
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return out, &Error{Args: args, Stderr: cleanStderr(stderr.String()), Err: err}
	}
	return out, nil
}

// runVisible runs a command with its output on the progress writer.
func (c CLI) runVisible(args ...string) error {
	path, err := c.path()
	if err != nil {
		return err
	}
	cmd := exec.Command(path, args...)
	cmd.Stdout = c.progress()
	cmd.Stderr = c.progress()
	if err := cmd.Run(); err != nil {
		return &Error{Args: args, Err: err}
	}
	return nil
}

// cleanStderr drops the progress lines ("[1/6] ...") of the container CLI.
func cleanStderr(s string) string {
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "[") {
			continue
		}
		lines = append(lines, l)
	}
	return strings.Join(lines, "; ")
}

func (c CLI) List(ctx context.Context, prefix string) ([]Container, error) {
	out, err := c.runContext(ctx, "list", "--all", "--format", "json")
	if err != nil {
		return nil, err
	}
	all, err := parseList(out)
	if err != nil {
		return nil, err
	}
	var list []Container
	for _, ct := range all {
		if strings.HasPrefix(ct.Name, prefix) {
			list = append(list, ct)
		}
	}
	return list, nil
}

// listEntry is the part of container list --format json crannog reads.
type listEntry struct {
	Configuration struct {
		ID string `json:"id"`
	} `json:"configuration"`
	Status struct {
		State    string `json:"state"`
		Networks []struct {
			Network     string `json:"network"`
			IPv4Address string `json:"ipv4Address"`
		} `json:"networks"`
	} `json:"status"`
}

func parseList(data []byte) ([]Container, error) {
	var entries []listEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("cannot parse the output of container list: %w", err)
	}
	list := make([]Container, 0, len(entries))
	for _, e := range entries {
		ct := Container{Name: e.Configuration.ID, State: e.Status.State}
		for _, n := range e.Status.Networks {
			ip, _, _ := strings.Cut(n.IPv4Address, "/")
			ct.Networks = append(ct.Networks, Attachment{Network: n.Network, IPv4: ip})
		}
		list = append(list, ct)
	}
	return list, nil
}

func (c CLI) ImageExists(name string) (bool, error) {
	_, err := c.run("image", "inspect", name)
	if err == nil {
		return true, nil
	}
	if exitCode(err) > 0 {
		return false, nil
	}
	return false, err
}

func (c CLI) Build(tag, contextDir string) error {
	return c.runVisible("build", "--tag", tag, contextDir)
}

func (c CLI) Pull(ref string) error {
	return c.runVisible("image", "pull", ref)
}

func (c CLI) Networks(ctx context.Context) ([]Network, error) {
	out, err := c.runContext(ctx, "network", "list", "--format", "json")
	if err != nil {
		return nil, err
	}
	return parseNetworks(out)
}

// networkEntry is the part of network list --format json crannog reads.
type networkEntry struct {
	ID     string `json:"id"`
	Status struct {
		IPv4Subnet string `json:"ipv4Subnet"`
	} `json:"status"`
}

func parseNetworks(data []byte) ([]Network, error) {
	var entries []networkEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("cannot parse the output of container network list: %w", err)
	}
	networks := make([]Network, 0, len(entries))
	for _, e := range entries {
		n := Network{Name: e.ID}
		if e.Status.IPv4Subnet != "" {
			subnet, err := netip.ParsePrefix(e.Status.IPv4Subnet)
			if err != nil {
				return nil, fmt.Errorf("cannot parse the subnet of network %s: %w", e.ID, err)
			}
			n.IPv4Subnet = subnet
		}
		networks = append(networks, n)
	}
	return networks, nil
}

func (c CLI) Volumes(ctx context.Context) ([]string, error) {
	out, err := c.runContext(ctx, "volume", "list", "--quiet")
	return strings.Fields(string(out)), err
}

func (c CLI) CreateNetwork(ctx context.Context, name string, subnet netip.Prefix) error {
	_, err := c.runContext(ctx, "network", "create", "--internal", "--subnet", subnet.String(), name)
	return err
}

func (c CLI) DeleteNetwork(ctx context.Context, name string) error {
	_, err := c.runContext(ctx, "network", "delete", name)
	return err
}

func (c CLI) CreateVolume(name string) error {
	_, err := c.run("volume", "create", name)
	return err
}

func (c CLI) DeleteVolume(name string) error {
	_, err := c.run("volume", "delete", name)
	return err
}

func (c CLI) Create(s Spec) error {
	_, err := c.run(append([]string{"create"}, s.args()...)...)
	return err
}

func (c CLI) Start(name string) error {
	_, err := c.run("start", name)
	return err
}

func (c CLI) Stop(names ...string) error {
	_, err := c.run(append([]string{"stop"}, names...)...)
	return err
}

func (c CLI) Delete(names ...string) error {
	_, err := c.run(append([]string{"delete", "--force"}, names...)...)
	return err
}

func (c CLI) Exec(ctx context.Context, name string, o ExecOptions, args ...string) ([]byte, error) {
	return c.runInput(ctx, o.Stdin, execArgs(name, o, args)...)
}

// execArgs returns the arguments of container exec.
func execArgs(name string, o ExecOptions, args []string) []string {
	a := append([]string{"exec"}, o.args()...)
	a = append(a, name)
	return append(a, args...)
}

func (c CLI) Attach(name string, o ExecOptions, files []*os.File, args ...string) (int, error) {
	path, err := c.path()
	if err != nil {
		return 0, err
	}
	cmd := exec.Command(path, execArgs(name, o, args)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.ExtraFiles = files

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer signal.Stop(signals)
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	done := make(chan struct{})
	go func() {
		for {
			select {
			case s := <-signals:
				if s == syscall.SIGTERM || s == syscall.SIGHUP {
					_ = cmd.Process.Signal(s)
				}
			case <-done:
				return
			}
		}
	}()
	err = cmd.Wait()
	close(done)
	return attachedExitCode(err)
}

// attachedExitCode returns the exit code of an attached command from the
// error of waiting for it.
func attachedExitCode(err error) (int, error) {
	if err == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return 0, err
	}
	if ws, ok := exitErr.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal()), nil
	}
	return exitErr.ExitCode(), nil
}

func (c CLI) Detach(name string, o ExecOptions, files []*os.File, args ...string) error {
	path, err := c.path()
	if err != nil {
		return err
	}
	// Without files of its own, the command reads from and writes to
	// /dev/null.
	cmd := exec.Command(path, execArgs(name, o, args)...)
	cmd.ExtraFiles = files
	// A process session of its own: a closing terminal hangs up the
	// session of this process only.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// Replace replaces this process with a command in a running container,
// with the standard input and outputs and the environment of this
// process. It only returns on errors. The remote helper (ADR 0015) and
// the ProxyCommand of the SSH causeway (ADR 0032) end this way.
func (c CLI) Replace(name string, o ExecOptions, args ...string) error {
	path, err := c.path()
	if err != nil {
		return err
	}
	err = syscall.Exec(path, append([]string{cli}, execArgs(name, o, args)...), os.Environ())
	return fmt.Errorf("cannot run %s: %w", path, err)
}
