package crannog

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/renameio/v2"

	"github.com/hettiger/crannog/internal/config"
	"github.com/hettiger/crannog/internal/git"
	"github.com/hettiger/crannog/internal/home"
	"github.com/hettiger/crannog/internal/hostfs"
	"github.com/hettiger/crannog/internal/instructions"
	"github.com/hettiger/crannog/internal/naming"
	"github.com/hettiger/crannog/internal/runtime"
	"github.com/hettiger/crannog/internal/setup"
	"github.com/hettiger/crannog/internal/shell"
	"github.com/hettiger/crannog/internal/ui"
)

// Conventions of the proxy causeway that crannog relies on; the default
// preset's iron-proxy.yaml spells them out (ADR 0023).
const (
	proxyDirInProxy  = "/etc/iron-proxy"
	proxyConfigFile  = "iron-proxy.yaml"
	proxyHealthURL   = "http://127.0.0.1:9090/healthz"
	proxyReloadURL   = "http://127.0.0.1:9092/v1/reload"
	proxyMemory      = "256M"
	proxyHostName    = "crannog-proxy"
	readyMarker      = "/tmp/ready"
	pollInterval     = 250 * time.Millisecond
	managementKeyEnv = "IRON_MANAGEMENT_API_KEY"
	caCertFile       = "ca.crt"
	caKeyFile        = "ca.key"
)

// commandTimeout bounds every command crannog runs itself in a crannog or
// against the runtime: the readiness probes, the scripts before a session,
// the destroy check, the proxy reload, container list and the network
// commands (ADR 0020, ADR 0036). Image builds, pulls, the repository
// transfer and sessions are not bounded.
const commandTimeout = 60 * time.Second

// bounded runs f with a context that ends after commandTimeout. It is the
// one place that applies the timeout.
func bounded[T any](f func(context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	return f(ctx)
}

// exec runs a command in a container, bounded.
func (m *Manager) exec(name string, o runtime.ExecOptions, args ...string) ([]byte, error) {
	return bounded(func(ctx context.Context) ([]byte, error) { return m.Runtime.Exec(ctx, name, o, args...) })
}

// list lists the containers with a name prefix, bounded.
func (m *Manager) list(prefix string) ([]runtime.Container, error) {
	return bounded(func(ctx context.Context) ([]runtime.Container, error) { return m.Runtime.List(ctx, prefix) })
}

// create builds a new crannog from an approved setup and starts it. On
// failure, it removes everything it created, the host directory included
// (the image stays). The caller has checked that nothing with the crannog's
// names existed before (leftovers), so the removal by name deletes nothing
// else.
func (m *Manager) create(t *target, hash string) (err error) {
	defer func() {
		if err != nil {
			if errors.Is(err, ui.ErrInterrupted) {
				m.UI.Warn("Removing what was created")
			} else {
				m.UI.Warn("Building the crannog failed; removing what was created")
			}
			rerr := m.remove(t)
			if rerr == nil {
				rerr = t.dir.removeAll()
			}
			if rerr != nil {
				m.UI.Warn("%v", rerr)
			}
		}
	}()

	approved, cfg, err := m.loadApproved(t, hash)
	if err != nil {
		return err
	}
	// Read before the build, so a broken global configuration does not
	// wait for it.
	pool, err := m.networkPool()
	if err != nil {
		return err
	}
	if err := t.dir.mkdirs(proxyDir, caDir, sessionsDir); err != nil {
		return err
	}
	if err := m.prepareHost(t, cfg); err != nil {
		return err
	}
	if err := m.prepareImages(approved, hash, cfg); err != nil {
		return err
	}

	if err := writeCA(t); err != nil {
		return err
	}
	if err := m.writeProxyConfig(t, approved); err != nil {
		return err
	}

	if err := m.UI.Step("Creating the crannog", "Created the crannog", func(context.Context) error {
		if err := m.createNetwork(t.names.Network, pool); err != nil {
			return err
		}
		for _, v := range []string{t.names.WorkVolume, t.names.StateVolume} {
			if err := m.Runtime.CreateVolume(v); err != nil {
				return err
			}
		}
		return m.createContainers(t, approved, cfg)
	}); err != nil {
		return err
	}
	if err := m.start(t, status{}); err != nil {
		return err
	}

	if err := m.UI.Step("Transferring the repository", "Transferred the repository", func(context.Context) error {
		repo := m.Repo.PathInCrannog()
		if _, err := m.exec(t.names.Container, runtime.ExecOptions{User: AgentUser},
			"sh", "-c", `set -e; mkdir -p "$1"; git init -q -b "$2" "$1"; git -C "$1" config receive.denyCurrentBranch updateInstead`,
			"sh", repo, t.branch); err != nil {
			return err
		}
		// All branches arrive as origin/* and only the start branch as a
		// local branch, like in a fresh clone (ADR 0015).
		return m.transferRepository(t)
	}); err != nil {
		return err
	}
	return t.dir.WriteHash(hash)
}

// transferRepository pushes directly to the crannog, not a configured push URL.
func (m *Manager) transferRepository(t *target) error {
	if err := git.PushToCrannog(m.Repo.Dir, t.names.URL, t.branch, m.UI.Out); err != nil {
		return fmt.Errorf("initial transfer of the repository: %w", err)
	}
	return nil
}

// prepareHost creates the directories crannog provides on the host: the
// agent homes, the caches and the repository's shared directory. It never
// writes into them: crannogs can write there (ADR 0014).
func (m *Manager) prepareHost(t *target, cfg *config.Config) error {
	for _, d := range []string{home.Agents, home.Cache, home.SharedPath(t.repoID)} {
		if err := hostfs.MkdirAll(m.CrannogHome.Root, d); err != nil {
			return err
		}
	}
	// Outside the anchors (ADR 0013): approved mount sources are checked
	// to exist, the runtime mounts them.
	for _, mt := range cfg.Mounts {
		if _, err := os.Stat(mt.Source); err != nil {
			return fmt.Errorf("mount source %s: %w", mt.Source, err)
		}
	}
	return nil
}

// prepareImages builds the crannog's image from the approved setup if it is
// missing and pulls the proxy image.
func (m *Manager) prepareImages(approved setup.Setup, hash string, cfg *config.Config) error {
	image := approved.ImageName()
	ok, err := m.Runtime.ImageExists(image)
	if err != nil {
		return err
	}
	if !ok {
		ctx := m.CrannogHome.Abs(filepath.Join(home.ApprovedPath(m.Repo.ID), hash, setup.ContainerDir))
		if err := m.UI.StepWithOutput("Building image "+ui.Dim(image), "Built image "+ui.Dim(image), func() error {
			return m.Runtime.Build(image, ctx)
		}); err != nil {
			return err
		}
	}
	ok, err = m.Runtime.ImageExists(cfg.Proxy.Image)
	if err != nil {
		return err
	}
	if !ok {
		return m.UI.StepWithOutput("Pulling "+ui.Dim(cfg.Proxy.Image), "Pulled "+ui.Dim(cfg.Proxy.Image), func() error {
			return m.Runtime.Pull(cfg.Proxy.Image)
		})
	}
	return nil
}

// createContainers creates the proxy and the crannog, both stopped.
func (m *Manager) createContainers(t *target, approved setup.Setup, cfg *config.Config) error {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	if err := m.Runtime.Create(runtime.Spec{
		Name:     t.names.Proxy,
		Image:    cfg.Proxy.Image,
		Memory:   proxyMemory,
		Networks: []string{"default", t.names.Network},
		// Only the host writes the proxy's directory (ADR 0014).
		Mounts: []runtime.Mount{{Source: t.dir.ProxyDir(), Target: proxyDirInProxy, ReadOnly: true}},
		// Secrets are only in the proxy's memory, never on the host's
		// disk (ADR 0033).
		Tmpfs: []string{secretsDirInProxy},
		// The management API listens on loopback in the proxy only;
		// crannog reads the key from the proxy's environment when it
		// reloads, so it is not stored anywhere else.
		Env:  []string{managementKeyEnv + "=" + hex.EncodeToString(key)},
		Args: []string{"-config", path.Join(proxyDirInProxy, proxyConfigFile)},
	}); err != nil {
		return err
	}

	mounts := []runtime.Mount{
		{Source: t.names.WorkVolume, Target: "/work"},
		{Source: t.names.StateVolume, Target: "/state"},
	}
	for _, mt := range cfg.Mounts {
		mounts = append(mounts, runtime.Mount{Source: mt.Source, Target: mt.Target, ReadOnly: mt.ReadOnly})
	}
	if err := m.Runtime.Create(runtime.Spec{
		Name:     t.names.Container,
		Image:    approved.ImageName(),
		CPUs:     cfg.Resources.CPUs,
		Memory:   cfg.Resources.Memory,
		Networks: []string{t.names.Network},
		Mounts:   mounts,
		Env:      cfg.EnvList(),
	}); err != nil {
		return err
	}
	// What the containers run with: sessions use it without reading the
	// host's environment again, and other values from the host are noticed
	// later (ADR 0025).
	if err := t.dir.WriteAgentsDirMount(agentsMount(cfg, m.CrannogHome.Abs(home.Agents))); err != nil {
		return err
	}
	return t.dir.WriteConfigChecksum(cfg.Checksum())
}

// agentsMount returns where an interpolated config mounts the agent homes
// writable in the crannog, or "".
func agentsMount(cfg *config.Config, agents string) string {
	for _, mt := range cfg.Mounts {
		if filepath.Clean(mt.Source) == agents && !mt.ReadOnly {
			return mt.Target
		}
	}
	return ""
}

// writeProxyConfig gives the proxy its copy of iron-proxy.yaml.
func (m *Manager) writeProxyConfig(t *target, approved setup.Setup) error {
	return writeProxyFile(t, approved[setup.ProxyFile].Data)
}

// readProxyFile and writeProxyFile access the proxy's iron-proxy.yaml.
func readProxyFile(t *target) ([]byte, error) {
	proxy, err := t.dir.open(proxyDir, false)
	if err != nil {
		return nil, err
	}
	defer proxy.Close()
	return proxy.ReadFile(proxyConfigFile)
}

func writeProxyFile(t *target, data []byte) error {
	proxy, err := t.dir.open(proxyDir, false)
	if err != nil {
		return err
	}
	defer proxy.Close()
	return renameio.WriteFile(proxyConfigFile, data, 0o644, renameio.WithRoot(proxy))
}

// start starts the proxy and the crannog if they are not running, waits
// until both are ready and adds the remote. The caller holds the lock.
func (m *Manager) start(t *target, st status) error {
	if err := m.checkRemote(t.names); err != nil {
		return err
	}
	if st.running() {
		return m.startParts(t, st)
	}
	return m.UI.Step("Starting the crannog", "Started the crannog", func(context.Context) error {
		return m.startParts(t, st)
	})
}

// startParts starts what of the crannog is not running and waits until
// it is ready.
func (m *Manager) startParts(t *target, st status) error {
	if !st.proxyRunning() {
		if err := m.Runtime.Start(t.names.Proxy); err != nil {
			return err
		}
	}
	if err := m.waitFor(t.names.Proxy, "the proxy to become healthy", func(ctx context.Context) bool {
		// -T ends the probe in the proxy, which keeps running when the
		// deadline kills the CLI.
		_, err := m.Runtime.Exec(ctx, t.names.Proxy, runtime.ExecOptions{}, "wget", "-q", "-T", "5", "-O", "/dev/null", proxyHealthURL)
		return err == nil
	}); err != nil {
		return err
	}
	// A proxy that just started has an empty tmpfs: it gets its secrets
	// before the crannog starts (ADR 0033). One that kept running without
	// its crannog, e.g. after a start that ended before this, self-repair
	// stopped.
	if !st.proxyRunning() {
		if err := m.syncSecrets(t); err != nil {
			return err
		}
	}
	if !st.running() {
		if err := m.Runtime.Start(t.names.Container); err != nil {
			return err
		}
	}
	// The entrypoint writes the boot id once the crannog is prepared
	// (ADR 0020).
	if err := m.waitFor(t.names.Container, "the readiness marker "+readyMarker+" with the current boot id", func(ctx context.Context) bool {
		_, err := m.Runtime.Exec(ctx, t.names.Container, runtime.ExecOptions{User: "root"}, "sh", "-c",
			`[ "$(cat `+readyMarker+` 2>/dev/null)" = "$(cat /proc/sys/kernel/random/boot_id)" ]`)
		return err == nil
	}); err != nil {
		return fmt.Errorf("%w; the image's entrypoint must write /proc/sys/kernel/random/boot_id to %s once the crannog is prepared", err, readyMarker)
	}
	return m.addRemote(t.names)
}

// waitFor polls ready until it holds, the container stopped or the
// command timeout passed. The probes share the deadline, so a hanging
// probe ends with it.
func (m *Manager) waitFor(container, what string, ready func(context.Context) bool) error {
	_, err := bounded(func(ctx context.Context) (struct{}, error) {
		for i := 0; ; i++ {
			if ready(ctx) {
				return struct{}{}, nil
			}
			if i%8 == 7 {
				list, err := m.Runtime.List(ctx, container)
				if err == nil && !hasRunning(list, container) {
					return struct{}{}, fmt.Errorf("%s stopped while waiting for %s; see container logs %s", container, what, container)
				}
			}
			select {
			case <-ctx.Done():
				return struct{}{}, fmt.Errorf("timed out after %s waiting for %s", commandTimeout, what)
			case <-time.After(pollInterval):
			}
		}
	})
	return err
}

func hasRunning(list []runtime.Container, name string) bool {
	for _, c := range list {
		if c.Name == name && c.State == runtime.StateRunning {
			return true
		}
	}
	return false
}

// stop stops the crannog and its proxy and removes the remote. The caller
// holds the lock.
func (m *Manager) stop(t *target) error {
	st, err := m.status(t.names)
	if err != nil {
		return err
	}
	var names []string
	if st.running() {
		names = append(names, t.names.Container)
	}
	if st.proxyRunning() {
		names = append(names, t.names.Proxy)
	}
	if len(names) == 0 {
		return m.removeRemote(t.names)
	}
	// The remote goes in the step: Ctrl-C lets the step finish, and a
	// stopped crannog must not keep it.
	return m.UI.Step("Stopping the crannog of "+ui.Branch(t.branch), "Stopped the crannog of "+ui.Branch(t.branch), func(context.Context) error {
		if err := m.Runtime.Stop(names...); err != nil {
			return err
		}
		return m.removeRemote(t.names)
	})
}

// rebuild replaces the proxy and the crannog with containers from an
// approved setup. Volumes, network, CA and the host directory stay; a
// missing network or state volume is created again, the caller has checked
// that the work volume exists. The new image is built first; a failing
// build leaves the old containers in place (ADR 0022). With start, the
// crannog is started afterwards; otherwise it stays stopped until the next
// session. o are the crannog's objects as the caller found them.
func (m *Manager) rebuild(t *target, hash string, o objects, start bool) error {
	approved, cfg, err := m.loadApproved(t, hash)
	if err != nil {
		return err
	}
	// Like create, read before the build, so a broken global configuration
	// does not wait for it, nor end the sessions and delete the containers.
	var pool netip.Prefix
	if !o.network {
		if pool, err = m.networkPool(); err != nil {
			return err
		}
	}
	if err := m.prepareHost(t, cfg); err != nil {
		return err
	}
	if err := m.prepareImages(approved, hash, cfg); err != nil {
		return err
	}
	if err := m.endSessions(t); err != nil {
		return err
	}
	if err := m.UI.Step("Rebuilding the crannog", "Rebuilt the crannog", func(context.Context) error {
		return m.replaceContainers(t, hash, approved, cfg, pool)
	}); err != nil {
		return err
	}
	if start {
		return m.start(t, status{})
	}
	return nil
}

// replaceContainers deletes the proxy and the crannog, creates what else
// is missing and creates both again from the approved setup. pool is the
// network pool if rebuild read it, the zero Prefix otherwise.
func (m *Manager) replaceContainers(t *target, hash string, approved setup.Setup, cfg *config.Config, pool netip.Prefix) error {
	o, err := m.objects(t)
	if err != nil {
		return err
	}
	var old []string
	if o.crannog != nil {
		old = append(old, t.names.Container)
	}
	if o.proxy != nil {
		old = append(old, t.names.Proxy)
	}
	if len(old) > 0 {
		if err := m.Runtime.Delete(old...); err != nil {
			return err
		}
	}
	if !o.network {
		// The network went missing after rebuild looked for it.
		if !pool.IsValid() {
			if pool, err = m.networkPool(); err != nil {
				return err
			}
		}
		if err := m.createNetwork(t.names.Network, pool); err != nil {
			return err
		}
	}
	if !o.state {
		if err := m.Runtime.CreateVolume(t.names.StateVolume); err != nil {
			return err
		}
	}
	if err := m.removeRemote(t.names); err != nil {
		return err
	}
	if err := m.writeProxyConfig(t, approved); err != nil {
		return err
	}
	if err := m.createContainers(t, approved, cfg); err != nil {
		return err
	}
	return t.dir.WriteHash(hash)
}

// reload gives the proxy a new iron-proxy.yaml and reloads it if it runs.
// Running sessions continue. If the proxy rejects the file, the old one is
// restored.
func (m *Manager) reload(t *target, hash string) error {
	approved, err := m.store().Get(hash)
	if err != nil {
		return err
	}
	old, err := readProxyFile(t)
	if err != nil {
		return err
	}
	if err := m.writeProxyConfig(t, approved); err != nil {
		return err
	}
	st, err := m.status(t.names)
	if err != nil {
		return err
	}
	if st.proxyRunning() {
		if err := m.UI.Step("Reloading the proxy", "Reloaded the proxy", func(context.Context) error {
			return m.reloadProxy(t)
		}); err != nil {
			if rerr := writeProxyFile(t, old); rerr == nil {
				_ = m.reloadProxy(t)
			}
			return fmt.Errorf("the proxy rejected the new %s, the old one stays: %w", setup.ProxyFile, err)
		}
	}
	return t.dir.WriteHash(hash)
}

func (m *Manager) reloadProxy(t *target) error {
	_, err := m.exec(t.names.Proxy, runtime.ExecOptions{}, "sh", "-c",
		`wget -q -O - --post-data= --header "Authorization: Bearer $`+managementKeyEnv+`" `+proxyReloadURL)
	return err
}

// prepareSession runs before every session: it maps crannog-proxy to the
// proxy's current address in /etc/hosts (ADR 0010), mirrors the git
// author of the host repository (ADR 0016), writes the managed
// instructions block (ADR 0029) and prepares the SSH causeway, which is
// optional: if that fails, the session starts with a warning.
func (m *Manager) prepareSession(t *target) error {
	st, err := m.status(t.names)
	if err != nil {
		return err
	}
	if st.proxy == nil {
		return errors.New("the proxy does not exist")
	}
	ip := st.proxy.IPv4On(t.names.Network)
	if ip == "" {
		return fmt.Errorf("the proxy has no address on %s", t.names.Network)
	}
	if _, err := m.exec(t.names.Container, runtime.ExecOptions{User: "root"}, "sh", "-c", hostsScript, "sh", ip, proxyHostName); err != nil {
		return fmt.Errorf("writing /etc/hosts: %w", err)
	}

	args := []string{"sh", "-c", authorScript, "sh", m.Repo.PathInCrannog()}
	for _, key := range []string{"user.name", "user.email"} {
		v, ok, err := git.Config(m.Repo.Dir, key)
		switch {
		case err != nil:
			return err
		case ok:
			args = append(args, "set", v)
		default:
			m.UI.Warn("git %s is not set for this repository on the host; commits in the crannog will fail", key)
			args = append(args, "unset", "")
		}
	}
	if _, err := m.exec(t.names.Container, runtime.ExecOptions{User: AgentUser}, args...); err != nil {
		return fmt.Errorf("setting the git author: %w", err)
	}
	if err := m.writeInstructions(t); err != nil {
		return err
	}
	if err := m.prepareSSH(t); err != nil {
		m.UI.Warn("SSH to the crannog is not available: %v", err)
	}
	return nil
}

// writeInstructions updates the managed instructions block in each agent's
// instruction file. It runs in the crannog, so the host never writes into
// the agent homes (ADR 0014). Their mount was recorded when the containers
// were created; without a writable one there is nothing to update.
func (m *Manager) writeInstructions(t *target) error {
	dir, err := t.dir.AgentsDirMount()
	if err != nil || dir == "" {
		return err
	}
	for _, a := range instructions.Agents {
		file := path.Join(dir, a.Name, a.File)
		o := runtime.ExecOptions{User: AgentUser}
		content, err := m.exec(t.names.Container, o, "sh", "-c", readInstructionsScript, "sh", file)
		if err != nil {
			return fmt.Errorf("reading %s: %w", file, err)
		}
		updated := instructions.Update(string(content), instructions.ManagedBlock)
		if updated == string(content) {
			continue
		}
		o.Stdin = strings.NewReader(updated)
		if _, err := m.exec(t.names.Container, o, "sh", "-c", writeInstructionsScript, "sh", file); err != nil {
			return fmt.Errorf("writing %s: %w", file, err)
		}
	}
	return nil
}

// readInstructionsScript creates the agent home and prints the instruction
// file $1, if it exists.
const readInstructionsScript = `mkdir -p "${1%/*}" && if [ -e "$1" ]; then cat "$1"; fi`

// writeInstructionsScript replaces the instruction file $1 with stdin.
const writeInstructionsScript = `cat > "$1.crannog-tmp" && mv -f "$1.crannog-tmp" "$1"`

// hostsScript writes "<ip> <name>" to /etc/hosts if it is missing or
// differs. It rewrites the file in place: the runtime provides it.
const hostsScript = `grep -qx "$1 $2" /etc/hosts && exit 0
grep -v " $2\$" /etc/hosts > /tmp/hosts.crannog || true
echo "$1 $2" >> /tmp/hosts.crannog
cat /tmp/hosts.crannog > /etc/hosts
rm -f /tmp/hosts.crannog`

// authorScript sets or unsets user.name and user.email in the repository
// in the crannog. Arguments: repo, then set|unset and the value per key.
const authorScript = `repo=$1
if [ "$2" = set ]; then git -C "$repo" config user.name "$3"; else git -C "$repo" config --unset-all user.name || :; fi
if [ "$4" = set ]; then git -C "$repo" config user.email "$5"; else git -C "$repo" config --unset-all user.email || :; fi`

// objects are the runtime objects that exist with a crannog's names.
type objects struct {
	status
	network, work, state bool
}

// objects finds the runtime objects of a crannog.
func (m *Manager) objects(t *target) (objects, error) {
	st, err := m.status(t.names)
	if err != nil {
		return objects{}, err
	}
	networks, err := bounded(m.Runtime.Networks)
	if err != nil {
		return objects{}, err
	}
	volumes, err := bounded(m.Runtime.Volumes)
	if err != nil {
		return objects{}, err
	}
	return objects{
		status:  st,
		network: hasNetwork(networks, t.names.Network),
		work:    slices.Contains(volumes, t.names.WorkVolume),
		state:   slices.Contains(volumes, t.names.StateVolume),
	}, nil
}

// describe lists the objects that exist, or the ones that are missing.
func (o objects) describe(n naming.Names, existing bool) []string {
	var out []string
	for _, e := range []struct {
		exists bool
		name   string
	}{
		{o.crannog != nil, "container " + n.Container},
		{o.proxy != nil, "container " + n.Proxy},
		{o.network, "network " + n.Network},
		{o.work, "volume " + n.WorkVolume},
		{o.state, "volume " + n.StateVolume},
	} {
		if e.exists == existing {
			out = append(out, e.name)
		}
	}
	return out
}

// errWorkVolumeMissing says that a crannog lost its work volume. Nothing
// replaces it: the repository in the crannog is gone with it.
func errWorkVolumeMissing(t *target) error {
	return fmt.Errorf("the work volume of the crannog of %s is missing, and the repository in the crannog with it; crannog destroy %s removes what is left, crannog checkout then builds the crannog anew",
		t.branch, shell.Quote(t.branch))
}

// noteMissing says what a crannog with its work volume lacks and that it
// is recreated. It returns whether anything is missing.
func (m *Manager) noteMissing(t *target, o objects) bool {
	missing := o.describe(t.names, false)
	if len(missing) == 0 {
		return false
	}
	m.UI.Warn("The crannog lacks the following resources; they are recreated, the work volume stays as it is")
	m.UI.Items(missing...)
	if !o.state {
		m.UI.Warn("Agents start without the state they kept in the crannog")
	}
	return true
}

// remove deletes everything of a crannog except the image and the host
// directory's lock: containers, network, volumes, remote and host state.
// It deletes only the runtime objects that exist: an interrupted build
// leaves any part of them, and the runtime fails on deleting a missing one.
// If a runtime object or the remote cannot be deleted, the host state
// stays, so the next checkout tries again.
func (m *Manager) remove(t *target) error {
	o, err := m.objects(t)
	if err != nil {
		return err
	}
	var errs []error
	var containers []string
	if o.crannog != nil {
		containers = append(containers, t.names.Container)
	}
	if o.proxy != nil {
		containers = append(containers, t.names.Proxy)
	}
	if len(containers) > 0 {
		errs = append(errs, m.Runtime.Delete(containers...))
	}
	if o.network {
		errs = append(errs, m.deleteNetwork(t.names.Network))
	}
	if o.work {
		errs = append(errs, m.Runtime.DeleteVolume(t.names.WorkVolume))
	}
	if o.state {
		errs = append(errs, m.Runtime.DeleteVolume(t.names.StateVolume))
	}
	errs = append(errs, m.removeRemote(t.names))
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return t.dir.clear()
}

// leftovers returns the containers, network and volumes that exist with the
// crannog's names.
func (m *Manager) leftovers(t *target) ([]string, error) {
	o, err := m.objects(t)
	if err != nil {
		return nil, err
	}
	return o.describe(t.names, true), nil
}
