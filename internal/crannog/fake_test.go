package crannog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/home"
	"github.com/hettiger/crannog/internal/keychain"
	"github.com/hettiger/crannog/internal/open"
	"github.com/hettiger/crannog/internal/openssh"
	"github.com/hettiger/crannog/internal/repository"
	"github.com/hettiger/crannog/internal/runtime"
	"github.com/hettiger/crannog/internal/testfs"
	"github.com/hettiger/crannog/internal/testgit"
	"github.com/hettiger/crannog/internal/ui"
)

// vmnetSubnet is a subnet vmnet picks for an internal network created
// without one, as crannogs built before ADR 0036 have.
var vmnetSubnet = netip.MustParsePrefix("192.168.128.0/24")

// fakeRuntime simulates the container CLI.
type fakeRuntime struct {
	containers map[string]*runtime.Container
	// networks are the networks by name, with their subnets.
	networks map[string]netip.Prefix
	volumes  map[string]bool
	images   map[string]bool
	specs    map[string]runtime.Spec
	calls    []string
	// files are the instruction files in the crannogs, by path.
	files map[string]string
	// secrets are the files in the tmpfs for secrets of the proxies, by
	// container and name. Starting a container empties it.
	secrets map[string]map[string]string
	// execHook, if set, can fail an Exec in a container, e.g. the proxy's
	// reload.
	execHook func(name string, args []string) error
	// createNetworkHook, if set, runs before CreateNetwork creates a
	// network and can fail it, e.g. after creating another network with
	// the same subnet, or hang until the context ends.
	createNetworkHook func(ctx context.Context, name string, subnet netip.Prefix) error
	// buildErr, if set, fails Build.
	buildErr error
	// detached are the session files of the detached sessions that run.
	detached []*os.File
	// detachErr, if set, fails Detach.
	detachErr error
	// pasted is the archive the last paste sent, by container.
	pasted map[string]string
}

func newFakeRuntime() *fakeRuntime {
	return &fakeRuntime{containers: map[string]*runtime.Container{}, networks: map[string]netip.Prefix{}, volumes: map[string]bool{}, images: map[string]bool{}, specs: map[string]runtime.Spec{}, files: map[string]string{}, secrets: map[string]map[string]string{}}
}

func (f *fakeRuntime) record(format string, args ...any) {
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
}

func (f *fakeRuntime) List(ctx context.Context, prefix string) ([]runtime.Container, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var list []runtime.Container
	for name, c := range f.containers {
		if strings.HasPrefix(name, prefix) {
			list = append(list, *c)
		}
	}
	return list, nil
}

func (f *fakeRuntime) ImageExists(name string) (bool, error) { return f.images[name], nil }

func (f *fakeRuntime) Build(tag, dir string) error {
	f.record("build %s", tag)
	if f.buildErr != nil {
		return f.buildErr
	}
	f.images[tag] = true
	return nil
}

func (f *fakeRuntime) Pull(ref string) error {
	f.record("pull %s", ref)
	f.images[ref] = true
	return nil
}

func (f *fakeRuntime) Networks(ctx context.Context) ([]runtime.Network, error) {
	var networks []runtime.Network
	for _, name := range slices.Sorted(maps.Keys(f.networks)) {
		networks = append(networks, runtime.Network{Name: name, IPv4Subnet: f.networks[name]})
	}
	return networks, ctx.Err()
}

func (f *fakeRuntime) Volumes(ctx context.Context) ([]string, error) {
	return slices.Collect(maps.Keys(f.volumes)), ctx.Err()
}

func (f *fakeRuntime) CreateNetwork(ctx context.Context, name string, subnet netip.Prefix) error {
	f.record("network create %s %s", name, subnet)
	if f.createNetworkHook != nil {
		if err := f.createNetworkHook(ctx, name, subnet); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, ok := f.networks[name]; ok {
		return fmt.Errorf("network %s already exists", name)
	}
	// Like the container CLI, which refuses overlapping subnets.
	for _, other := range slices.Sorted(maps.Keys(f.networks)) {
		if s := f.networks[other]; s.IsValid() && s.Overlaps(subnet) {
			return fmt.Errorf("IPv4 subnet %s overlaps an existing network with subnet %s", subnet, s)
		}
	}
	f.networks[name] = subnet
	return nil
}

func (f *fakeRuntime) DeleteNetwork(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.record("network delete %s", name)
	// Like the container CLI, which does not say that the network is
	// missing.
	if _, ok := f.networks[name]; !ok {
		return fmt.Errorf("failed to delete one or more networks: [%q]", name)
	}
	delete(f.networks, name)
	return nil
}

func (f *fakeRuntime) CreateVolume(name string) error {
	f.record("volume create %s", name)
	f.volumes[name] = true
	return nil
}

func (f *fakeRuntime) DeleteVolume(name string) error {
	f.record("volume delete %s", name)
	if !f.volumes[name] {
		return fmt.Errorf("failed to delete one or more volumes: [%q]", name)
	}
	delete(f.volumes, name)
	return nil
}

func (f *fakeRuntime) Create(s runtime.Spec) error {
	f.record("create %s %s", s.Name, s.Image)
	c := &runtime.Container{Name: s.Name, State: runtime.StateStopped}
	for i, n := range s.Networks {
		c.Networks = append(c.Networks, runtime.Attachment{Network: n, IPv4: fmt.Sprintf("192.168.70.%d", i+2)})
	}
	f.containers[s.Name] = c
	f.specs[s.Name] = s
	return nil
}

func (f *fakeRuntime) Start(name string) error {
	f.record("start %s", name)
	f.containers[name].State = runtime.StateRunning
	delete(f.secrets, name)
	return nil
}

func (f *fakeRuntime) Stop(names ...string) error {
	f.record("stop %s", strings.Join(names, " "))
	for _, n := range names {
		f.containers[n].State = runtime.StateStopped
	}
	return nil
}

func (f *fakeRuntime) Delete(names ...string) error {
	f.record("delete %s", strings.Join(names, " "))
	for _, n := range names {
		delete(f.containers, n)
	}
	return nil
}

func (f *fakeRuntime) Exec(ctx context.Context, name string, o runtime.ExecOptions, args ...string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c := f.containers[name]; c == nil || c.State != runtime.StateRunning {
		return nil, fmt.Errorf("container %s is not running", name)
	}
	f.record("exec %s %s", name, args[0])
	if len(args) == 5 && args[2] == signalScript && args[4] == "term" {
		f.endDetached()
	}
	if f.execHook != nil {
		if err := f.execHook(name, args); err != nil {
			return nil, err
		}
	}
	if len(args) == 6 && args[2] == pasteScript {
		if o.User != AgentUser {
			return nil, fmt.Errorf("a paste must unpack as %s, not %q", AgentUser, o.User)
		}
		data, err := io.ReadAll(o.Stdin)
		if f.pasted == nil {
			f.pasted = map[string]string{}
		}
		f.pasted[name] = string(data)
		return []byte(args[4] + "/" + args[5] + "\n"), err
	}
	if len(args) == 5 && args[2] == readInstructionsScript {
		return []byte(f.files[args[4]]), nil
	}
	if len(args) == 5 && args[2] == sshKeysScript {
		data, err := io.ReadAll(o.Stdin)
		f.files[sshDirInCrannog+"/"+hostKeyFile] = string(data)
		f.files[sshDirInCrannog+"/authorized_keys"] = args[4] + "\n"
		return nil, err
	}
	if len(args) == 5 && args[2] == writeInstructionsScript {
		data, err := io.ReadAll(o.Stdin)
		f.files[args[4]] = string(data)
		return nil, err
	}
	if len(args) == 5 && args[2] == checkTmpfsScript {
		if slices.Contains(f.specs[name].Tmpfs, args[4]) {
			return []byte("tmpfs\n"), nil
		}
		return nil, nil
	}
	if len(args) == 6 && args[2] == writeSecretScript {
		data, err := io.ReadAll(o.Stdin)
		if f.secrets[name] == nil {
			f.secrets[name] = map[string]string{}
		}
		f.secrets[name][args[5]] = string(data)
		return nil, err
	}
	if len(args) >= 5 && args[2] == pruneSecretsScript {
		for n := range f.secrets[name] {
			if !slices.Contains(args[5:], n) {
				delete(f.secrets[name], n)
			}
		}
	}
	return nil, nil
}

func (f *fakeRuntime) Attach(name string, o runtime.ExecOptions, files []*os.File, args ...string) (int, error) {
	return 0, checkSession(o, args)
}

// checkSession fails unless a session runs as the agent user in a working
// directory, through the session script.
func checkSession(o runtime.ExecOptions, args []string) error {
	if o.User != AgentUser || !strings.HasPrefix(o.Workdir, "/work/") {
		return fmt.Errorf("a session must run as %s in the repository, not as %q in %q", AgentUser, o.User, o.Workdir)
	}
	if len(args) != 5 || args[2] != sessionScript {
		return fmt.Errorf("a session must run the session script, not %q", args)
	}
	return nil
}

// Detach keeps the files open like the container CLI in the background,
// until the programs in the crannog are asked to end.
func (f *fakeRuntime) Detach(name string, o runtime.ExecOptions, files []*os.File, args ...string) error {
	if c := f.containers[name]; c == nil || c.State != runtime.StateRunning {
		return fmt.Errorf("container %s is not running", name)
	}
	if err := checkSession(o, args); err != nil {
		return err
	}
	if o.Interactive || o.TTY {
		return errors.New("a detached session has no terminal and no input")
	}
	f.record("detach %s %s", name, args[len(args)-1])
	if f.detachErr != nil {
		return f.detachErr
	}
	for _, file := range files {
		fd, err := syscall.Dup(int(file.Fd()))
		if err != nil {
			return err
		}
		f.detached = append(f.detached, os.NewFile(uintptr(fd), file.Name()))
	}
	return nil
}

// endDetached ends the detached sessions.
func (f *fakeRuntime) endDetached() {
	for _, file := range f.detached {
		file.Close()
	}
	f.detached = nil
}

// fixture is a repository with a manager on a fake runtime.
type fixture struct {
	t       *testing.T
	dir     string
	m       *Manager
	rt      *fakeRuntime
	ssh     *fakeSSH
	opener  *fakeOpener
	tcp     *fakeTCPChecker
	prompt  *fakePrompter
	kc      *fakeKeychain
	out     *bytes.Buffer
	hostEnv map[string]string
}

type fakePrompter struct {
	terminal bool
	answer   bool
	asked    []string
	// interrupt simulates Ctrl-C during every step whose action does not
	// stop: the action finishes, Wait returns ui.ErrInterrupted.
	interrupt bool
}

func (p *fakePrompter) Interactive() bool { return p.terminal }
func (p *fakePrompter) Ask(q string) (bool, error) {
	p.asked = append(p.asked, q)
	return p.answer, nil
}
func (p *fakePrompter) Pick(string, []string) (string, error) { return "", nil }
func (p *fakePrompter) Wait(_ string, action func(context.Context) error) error {
	err := action(context.Background())
	if err == nil && p.interrupt {
		return ui.ErrInterrupted
	}
	return err
}

// fakeSSH simulates ssh on the host.
type fakeSSH struct {
	// config is what ssh -G prints for any host.
	config map[string][]string
	// replaced is the host and options of Replace.
	replaced []any
}

func (f *fakeSSH) Config(ctx context.Context, host string) (map[string][]string, error) {
	return f.config, ctx.Err()
}

func (f *fakeSSH) Replace(host string, o openssh.Options) error {
	f.replaced = []any{host, o}
	return errors.New("replaced")
}

// fakeOpener records what open would open.
type fakeOpener struct {
	opened []string
}

func (f *fakeOpener) ZedSSH(host, dir string) error {
	f.opened = append(f.opened, "zed "+host+" "+dir)
	return nil
}

func (f *fakeOpener) Web(insecure bool, ip netip.Addr, port uint16) error {
	f.opened = append(f.opened, open.WebURL(insecure, ip, port))
	return nil
}

func (f *fakeOpener) Database(db open.Database, ip netip.Addr, port uint16) error {
	f.opened = append(f.opened, open.DatabaseURL(db, ip, port))
	return nil
}

// fakeTCPChecker records the checked addresses; answers says whether
// something accepts connections there.
type fakeTCPChecker struct {
	checked []netip.AddrPort
	answers bool
}

func (f *fakeTCPChecker) Accepts(ctx context.Context, addr netip.AddrPort) error {
	f.checked = append(f.checked, addr)
	if !f.answers {
		return errors.New("connection refused")
	}
	return ctx.Err()
}

func newFixture(t *testing.T) *fixture {
	dir := testgit.Init(t)
	repo, err := repository.Open(dir)
	require.NoError(t, err)
	f := &fixture{
		t:       t,
		dir:     dir,
		rt:      newFakeRuntime(),
		ssh:     &fakeSSH{config: map[string][]string{}},
		opener:  &fakeOpener{},
		tcp:     &fakeTCPChecker{},
		prompt:  &fakePrompter{},
		out:     &bytes.Buffer{},
		hostEnv: map[string]string{},
	}
	t.Cleanup(f.rt.endDetached)
	userHome := t.TempDir()
	t.Setenv("HOME", userHome)
	h, err := home.OpenCrannogHome()
	require.NoError(t, err)
	t.Cleanup(func() { h.Close() })
	f.kc = &fakeKeychain{t: t, root: h.Root, items: map[keychain.Item]string{}, labels: map[keychain.Item]string{}}
	f.m = &Manager{
		CrannogHome: h,
		Repo:        repo,
		Runtime:     f.rt,
		UI:          &ui.UI{Prompter: f.prompt, Out: f.out},
		LookupEnv: func(k string) (string, bool) {
			v, ok := f.hostEnv[k]
			return v, ok
		},
		UserHome:     userHome,
		Executable:   "/usr/local/bin/crannog",
		ContainerCLI: "/usr/local/bin/container",
		SSHClient:    f.ssh,
		Opener:       f.opener,
		TCPChecker:   f.tcp,
		Keychain:     f.kc,
	}
	return f
}

// userRoot is the user's home directory, outside ~/.crannog.
// userRoot opens the user's home of the fixture, a t.TempDir() that holds
// ~/.crannog.
func (f *fixture) userRoot() *os.Root { return testfs.Root(f.t, f.m.UserHome) }

func (f *fixture) target(branch string) *target {
	t, err := f.m.target(branch)
	require.NoError(f.t, err)
	return t
}

// stubHelper puts a git-remote-crannog on PATH that fails, so the check
// for it passes and nothing reaches a real crannog.
func stubHelper(t *testing.T) {
	t.Helper()
	helperDir := t.TempDir()
	testfs.WriteFile(t, testfs.Root(t, helperDir), "git-remote-crannog", "#!/bin/sh\nexit 1\n", 0o755)
	t.Setenv("PATH", helperDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// redirectURL makes git push and fetch to the crannog's URL go to a bare
// repository instead, so the initial transfer and the destroy check work
// without a crannog. It returns the bare repository.
func (f *fixture) redirectURL(tg *target) string {
	dir := f.t.TempDir()
	bare := filepath.Join(dir, "bare.git")
	testgit.Git(f.t, dir, "init", "--bare", "-q", "bare.git")
	testgit.Git(f.t, f.dir, "config", "url."+bare+".insteadOf", tg.names.URL)
	return bare
}

// calls returns the recorded runtime calls that start with prefix.
func (f *fakeRuntime) callsWith(prefix string) []string {
	var out []string
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			out = append(out, c)
		}
	}
	return out
}

// fakeKeychain simulates crannog's keychain. Create writes the keychain
// file into the crannog home, as security does.
type fakeKeychain struct {
	t      *testing.T
	root   *os.Root
	items  map[keychain.Item]string
	labels map[keychain.Item]string
	// noLogin simulates a login keychain without crannog's item.
	noLogin bool
	created int
	// deleteFails makes deleting the items of these services fail.
	deleteFails map[string]bool
}

func (k *fakeKeychain) Create() error {
	if k.noLogin {
		return keychain.ErrNoLoginItem
	}
	k.created++
	testfs.WriteFile(k.t, k.root, home.SecretsKeychain, "keychain", 0o600)
	return nil
}

func (k *fakeKeychain) Unlock() error {
	if k.noLogin {
		return keychain.ErrNoLoginItem
	}
	return nil
}

func (k *fakeKeychain) Set(service, account, label, value string) error {
	it := keychain.Item{Service: service, Account: account}
	k.items[it] = value
	k.labels[it] = label
	return nil
}

func (k *fakeKeychain) Get(service, account string) (string, bool, error) {
	v, ok := k.items[keychain.Item{Service: service, Account: account}]
	return v, ok, nil
}

func (k *fakeKeychain) Delete(service, account string) error {
	if k.deleteFails[service] {
		return fmt.Errorf("security delete-generic-password: %s cannot be deleted", service)
	}
	delete(k.items, keychain.Item{Service: service, Account: account})
	return nil
}

func (k *fakeKeychain) Items() ([]keychain.Item, error) {
	return slices.SortedFunc(maps.Keys(k.items), func(a, b keychain.Item) int {
		return strings.Compare(a.Service+" "+a.Account, b.Service+" "+b.Account)
	}), nil
}
