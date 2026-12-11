// Package crannog builds, starts, stops and destroys a repository's
// crannogs and runs sessions in them.
package crannog

import (
	"bytes"
	"context"
	"fmt"
	"net/netip"
	"os"

	"github.com/google/renameio/v2"

	"github.com/hettiger/crannog/internal/config"
	"github.com/hettiger/crannog/internal/git"
	"github.com/hettiger/crannog/internal/home"
	"github.com/hettiger/crannog/internal/keychain"
	"github.com/hettiger/crannog/internal/macos"
	"github.com/hettiger/crannog/internal/naming"
	"github.com/hettiger/crannog/internal/open"
	"github.com/hettiger/crannog/internal/openssh"
	"github.com/hettiger/crannog/internal/repository"
	"github.com/hettiger/crannog/internal/runtime"
	"github.com/hettiger/crannog/internal/setup"
	"github.com/hettiger/crannog/internal/slug"
	"github.com/hettiger/crannog/internal/tar"
	"github.com/hettiger/crannog/internal/tcpcheck"
	"github.com/hettiger/crannog/internal/ui"
)

// AgentUser is the user agents and sessions run as (ADR 0011).
const AgentUser = "agent"

// Manager handles the crannogs of one repository.
type Manager struct {
	CrannogHome home.CrannogHome
	Repo        *repository.Repository
	Runtime     runtime.Runtime
	UI          *ui.UI
	// LookupEnv reads the host's environment for interpolation.
	LookupEnv func(string) (string, bool)
	// UserHome is the user's home directory, for ~/ in mounts.
	UserHome string
	// Executable is the path of the running crannog binary, which the
	// ProxyCommand of the SSH causeway runs.
	Executable string
	// ContainerCLI is the path of the container CLI, which the
	// ProxyCommand passes on: apps started from the Dock have a short PATH
	// without it.
	ContainerCLI string
	// SSHClient runs ssh on the host for crannog ssh.
	SSHClient SSHClient
	// Opener opens crannogs in apps on the host for crannog open.
	Opener Opener
	// TCPChecker checks that a server in a crannog accepts connections,
	// for crannog open.
	TCPChecker TCPChecker
	// Keychain is crannog's keychain of secrets.
	Keychain Keychain
	// Pasteboard reads the Mac's clipboard for crannog paste.
	Pasteboard PasteboardReader
	// Packer packs the files crannog paste copies.
	Packer Packer

	// repoErr is why Repo is nil, for the commands that work outside a
	// repository (NewOutsideRepository).
	repoErr error
}

// SSHClient runs the system ssh with the user's SSH configuration
// (package openssh).
type SSHClient interface {
	// Config returns the options ssh would use for host, by option name
	// in lower case.
	Config(ctx context.Context, host string) (map[string][]string, error)
	// Replace replaces this process with ssh to host.
	Replace(host string, o openssh.Options) error
}

// Opener opens URLs in apps on the host (package open).
type Opener interface {
	// ZedSSH opens the directory dir on the SSH host host in Zed.
	ZedSSH(host, dir string) error
	// Web opens open.WebURL(insecure, ip, port) in the browser.
	Web(insecure bool, ip netip.Addr, port uint16) error
	// Database opens open.DatabaseURL(db, ip, port) in a database client.
	Database(db open.Database, ip netip.Addr, port uint16) error
}

// TCPChecker checks addresses for crannog open (package tcpcheck).
type TCPChecker interface {
	// Accepts returns nil if something accepts a TCP connection on addr.
	Accepts(ctx context.Context, addr netip.AddrPort) error
}

// New returns a manager for the repository of the current directory.
func New(u *ui.UI) (*Manager, error) {
	return newManager(u, true)
}

// NewOutsideRepository returns a manager like New, also outside a
// repository: then Repo is nil, and what needs one fails with the reason.
func NewOutsideRepository(u *ui.UI) (*Manager, error) {
	return newManager(u, false)
}

// newManager returns a manager; with needRepo, outside a repository it
// fails before it opens ~/.crannog.
func newManager(u *ui.UI, needRepo bool) (*Manager, error) {
	containerCLI, err := runtime.LookPathCLI()
	if err != nil {
		return nil, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	repo, repoErr := repository.Open(cwd)
	if repoErr != nil && needRepo {
		return nil, repoErr
	}
	h, err := home.OpenCrannogHome()
	if err != nil {
		return nil, err
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return &Manager{
		CrannogHome:  h,
		Repo:         repo,
		Runtime:      runtime.CLI{Progress: u.Out, Path: containerCLI},
		UI:           u,
		LookupEnv:    os.LookupEnv,
		UserHome:     userHome,
		Executable:   exe,
		ContainerCLI: containerCLI,
		SSHClient:    openssh.Client{},
		Opener:       open.Opener{},
		TCPChecker:   tcpcheck.Checker{},
		Keychain:     &systemKeychain{Keychain: keychain.Keychain{Path: h.Abs(home.SecretsKeychain)}},
		Pasteboard:   macos.Client{},
		Packer:       tar.Packer{},
		repoErr:      repoErr,
	}, nil
}

// target is the crannog of one start branch.
type target struct {
	branch string
	// repoID is the id of the crannog's repository.
	repoID string
	names  naming.Names
	dir    HostDir
}

// target returns the crannog of branch. It refuses if the crannog's host
// directory names another branch (ADR 0017).
func (m *Manager) target(branch string) (*target, error) {
	s := slug.BranchSlug(branch)
	t := &target{
		branch: branch,
		repoID: m.Repo.ID,
		names:  naming.New(m.Repo.ID8(), s),
		dir:    newHostDir(m.CrannogHome, m.Repo.ID, s),
	}
	recorded, err := t.dir.Branch()
	if err != nil {
		return nil, err
	}
	if recorded != "" && recorded != branch {
		return nil, fmt.Errorf("the crannog directory %s belongs to branch %q, not %q", t.dir.Dir, recorded, branch)
	}
	return t, nil
}

func (m *Manager) store() setup.Store {
	return setup.Store{Root: m.CrannogHome.Root, Dir: home.ApprovedPath(m.Repo.ID)}
}

// vars returns the variables for interpolating the crannog's config.yml.
func (m *Manager) vars(t *target) config.Vars {
	return config.Vars{
		Crannog: map[string]string{
			config.AgentsDir: m.CrannogHome.Abs(home.Agents),
			config.CacheDir:  m.CrannogHome.Abs(home.Cache),
			config.CADir:     t.dir.CADir(),
			config.SharedDir: m.CrannogHome.Abs(home.SharedPath(t.repoID)),
			config.RepoDir:   m.Repo.PathInCrannog(),
			config.ProxyURL:  config.ProxyURLValue,
		},
		Host: m.LookupEnv,
	}
}

// approvedConfig reads the config.yml of an approved setup as written,
// without interpolation: what a session needs to start does not depend on
// values from the host (ADR 0025).
func (m *Manager) approvedConfig(hash string) (setup.Setup, *config.Config, error) {
	s, err := m.store().Get(hash)
	if err != nil {
		return nil, nil, err
	}
	c, err := config.Parse(s[setup.ConfigFile].Data)
	if err != nil {
		return nil, nil, err
	}
	return s, c, nil
}

// loadApproved reads an approved setup and its config.yml, interpolated
// with the host's current environment and the secrets that apply, for a
// build or rebuild.
func (m *Manager) loadApproved(t *target, hash string) (setup.Setup, *config.Config, error) {
	s, c, err := m.approvedConfig(hash)
	if err != nil {
		return nil, nil, err
	}
	c, err = m.expand(t, c)
	if err != nil {
		return nil, nil, err
	}
	return s, c, nil
}

// expand interpolates a crannog's config.yml with the host's current
// environment and adds the variables of the secrets that apply to the
// crannog. Every expansion for a crannog goes through it, so that review
// and a build or rebuild see the same values.
func (m *Manager) expand(t *target, c *config.Config) (*config.Config, error) {
	secrets, err := m.appliedSecrets(t, c)
	if err != nil {
		return nil, err
	}
	return c.Expand(m.vars(t), m.UserHome, secrets)
}

// status is the runtime state of a crannog's containers.
type status struct {
	crannog *runtime.Container
	proxy   *runtime.Container
}

func (s status) running() bool {
	return s.crannog != nil && s.crannog.State == runtime.StateRunning
}

func (s status) proxyRunning() bool {
	return s.proxy != nil && s.proxy.State == runtime.StateRunning
}

func (m *Manager) status(n naming.Names) (status, error) {
	list, err := m.list(n.Container)
	if err != nil {
		return status{}, err
	}
	var s status
	for i := range list {
		switch list[i].Name {
		case n.Container:
			s.crannog = &list[i]
		case n.Proxy:
			s.proxy = &list[i]
		}
	}
	return s, nil
}

// remoteURL returns the URL of a remote, or "" if it does not exist.
func (m *Manager) remoteURL(name string) (string, error) {
	return git.RemoteURL(m.Repo.Dir, name)
}

// checkRemote fails if a remote with the crannog's remote name but another
// URL exists: it is the user's, and crannog refuses to start (ADR 0015).
func (m *Manager) checkRemote(n naming.Names) error {
	url, err := m.remoteURL(n.Remote)
	if err != nil {
		return err
	}
	if url != "" && url != n.URL {
		return fmt.Errorf("a remote named %s already exists (%s); rename or remove it", n.Remote, url)
	}
	return nil
}

// recordPath writes the repository's git common dir, from which its id is
// derived, to repositories/<id>/path (ADR 0021).
func (m *Manager) recordPath() error {
	r, err := m.CrannogHome.OpenDir(home.RepositoryPath(m.Repo.ID), true)
	if err != nil {
		return err
	}
	defer r.Close()
	want := []byte(m.Repo.CommonDir + "\n")
	if got, err := r.ReadFile(home.PathFile); err == nil && bytes.Equal(got, want) {
		return nil
	}
	return renameio.WriteFile(home.PathFile, want, 0o644, renameio.WithRoot(r))
}

// addRemote adds the crannog's remote, unless it exists. A remote of that
// name with another URL is the user's: an error, see checkRemote.
func (m *Manager) addRemote(n naming.Names) error {
	url, err := m.remoteURL(n.Remote)
	switch {
	case err != nil:
		return err
	case url == n.URL:
		return nil
	case url != "":
		return fmt.Errorf("a remote named %s already exists (%s); rename or remove it", n.Remote, url)
	}
	return git.AddRemote(m.Repo.Dir, n.Remote, n.URL)
}

// removeRemote removes the crannog's remote, but never a remote of that
// name with another URL or other fetch mappings.
func (m *Manager) removeRemote(n naming.Names) error {
	return git.RemoveRemote(m.Repo.Dir, n.Remote, n.URL)
}
