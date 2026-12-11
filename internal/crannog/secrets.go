package crannog

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/hettiger/crannog/internal/config"
	"github.com/hettiger/crannog/internal/home"
	"github.com/hettiger/crannog/internal/keychain"
	"github.com/hettiger/crannog/internal/naming"
	"github.com/hettiger/crannog/internal/repository"
	"github.com/hettiger/crannog/internal/runtime"
	"github.com/hettiger/crannog/internal/secret"
	"github.com/hettiger/crannog/internal/session"
	"github.com/hettiger/crannog/internal/ui"
)

// secretsDirInProxy is the tmpfs in the proxy that holds the secrets of
// the crannog, one file per name (ADR 0033).
const secretsDirInProxy = "/run/secrets"

// maxSecretSize bounds a secret's value. It goes as hex on a command line
// of security -i, which takes at most 4 KiB (package keychain); with the
// label bounded by maxLabelSize, 1.5 KiB fit.
const maxSecretSize = 1536

// maxLabelSize bounds the label of a keychain item, which only describes
// it.
const maxLabelSize = 256

// Keychain is crannog's keychain of secrets in ~/.crannog (package
// keychain). Tests use a fake.
type Keychain interface {
	// Create creates the keychain with the password kept in the login
	// keychain and leaves it unlocked.
	Create() error
	// Unlock unlocks the keychain with the password kept in the login
	// keychain.
	Unlock() error
	Set(service, account, label, value string) error
	Get(service, account string) (string, bool, error)
	// Delete deletes an item; a missing one is no error.
	Delete(service, account string) error
	Items() ([]keychain.Item, error)
}

// systemKeychain is crannog's keychain through security. It reads the
// password from the login keychain once.
type systemKeychain struct {
	keychain.Keychain
	unlocked bool
}

func (k *systemKeychain) Create() error {
	pw, err := keychain.LoginPassword()
	if err != nil {
		return err
	}
	if err := k.Keychain.Create(pw); err != nil {
		return err
	}
	k.unlocked = true
	return nil
}

func (k *systemKeychain) Unlock() error {
	if k.unlocked {
		return nil
	}
	pw, err := keychain.LoginPassword()
	if err != nil {
		return err
	}
	if err := k.Keychain.Unlock(pw); err != nil {
		return err
	}
	k.unlocked = true
	return nil
}

// keychainExists reports whether crannog's keychain exists. It must be a
// regular file in a directory, neither a symlink: security follows them
// (ADR 0013).
func (m *Manager) keychainExists() (bool, error) {
	dir, err := m.CrannogHome.OpenDir(home.Secrets, false)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer dir.Close()
	info, err := dir.Lstat(home.SecretsKeychainFile)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("%s is not a regular file", m.CrannogHome.Abs(home.SecretsKeychain))
	}
	return true, nil
}

// openKeychain unlocks crannog's keychain and reports whether it exists.
// With create, a missing one is created.
func (m *Manager) openKeychain(create bool) (bool, error) {
	exists, err := m.keychainExists()
	if err != nil {
		return false, err
	}
	if exists {
		return true, m.Keychain.Unlock()
	}
	if !create {
		return false, nil
	}
	dir, err := privateDir(m.CrannogHome.Root, home.Secrets)
	if err != nil {
		return false, err
	}
	if err := dir.Close(); err != nil {
		return false, err
	}
	if err := m.Keychain.Create(); err != nil {
		return false, err
	}
	if exists, err := m.keychainExists(); err != nil || !exists {
		return false, errors.Join(err, fmt.Errorf("security did not create %s", m.CrannogHome.Abs(home.SecretsKeychain)))
	}
	m.UI.Done("Created crannog's keychain %s; its password is kept in your login keychain", ui.Dim(m.CrannogHome.Abs(home.SecretsKeychain)))
	return true, nil
}

// secretItems returns the secrets in crannog's keychain, which the caller
// opened. Items crannog did not write are left out.
func (m *Manager) secretItems() ([]secret.Item, error) {
	items, err := m.Keychain.Items()
	if err != nil {
		return nil, err
	}
	var out []secret.Item
	for _, it := range items {
		l, ok := secret.ParseService(it.Service)
		if ok && secret.CheckName(it.Account) == nil {
			out = append(out, secret.Item{Level: l, Name: it.Account})
		}
	}
	return out, nil
}

// appliedSecrets returns the names of the secrets that apply to the
// crannog, on any level, for the variables the secret_env of its config.yml
// sets for them. Only a config.yml with secret_env reads crannog's
// keychain; without the keychain, no secret applies.
func (m *Manager) appliedSecrets(t *target, c *config.Config) ([]string, error) {
	if len(c.SecretEnv) == 0 {
		return nil, nil
	}
	ok, err := m.openKeychain(false)
	if err != nil || !ok {
		return nil, err
	}
	items, err := m.secretItems()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, u := range secret.Resolve(items, t.repoID, t.names.Slug) {
		names = append(names, u.Name)
	}
	return names, nil
}

// printSecretEnvHint says when a changed secret reaches the variables a
// setup sets for it: crannog secret set and unset rebuild nothing (ADR
// 0033).
func (m *Manager) printSecretEnvHint(name string) {
	m.UI.Info("Environment variables a setup sets for %s take effect with crannog apply", name)
}

// checkTmpfsScript prints tmpfs if $1 is a tmpfs: crannog writes secrets
// nowhere else.
const checkTmpfsScript = `if grep -q "^[^ ]* $1 tmpfs " /proc/mounts; then echo tmpfs; fi`

// writeSecretScript writes stdin to the secret $2 in the directory $1,
// readable by the proxy's user only.
const writeSecretScript = `umask 077 && cat > "$1/.$2.tmp" && mv -f "$1/.$2.tmp" "$1/$2"`

// pruneSecretsScript removes every file in the directory $1 that is not
// named by one of the further arguments.
const pruneSecretsScript = `cd "$1" || exit 1
shift
for f in * .[!.]* ..?*; do
  [ -e "$f" ] || continue
  keep=
  for n do [ "$f" = "$n" ] && keep=1; done
  [ -n "$keep" ] || rm -f -- "$f"
done`

// syncSecrets gives the running proxy of a crannog exactly the secrets
// that apply to it, each from the most specific level, and reloads it.
// Without crannog's keychain there is nothing to give. The caller holds
// the crannog's lock.
func (m *Manager) syncSecrets(t *target) error {
	ok, err := m.openKeychain(false)
	if err != nil || !ok {
		return err
	}
	items, err := m.secretItems()
	if err != nil {
		return err
	}
	uses := secret.Resolve(items, t.repoID, t.names.Slug)
	if len(uses) > 0 {
		out, err := m.exec(t.names.Proxy, runtime.ExecOptions{}, "sh", "-c", checkTmpfsScript, "sh", secretsDirInProxy)
		if err != nil {
			return fmt.Errorf("checking the tmpfs of the proxy of the crannog of %s: %w", t.branch, err)
		}
		if strings.TrimSpace(string(out)) != "tmpfs" {
			return fmt.Errorf("the proxy of the crannog of %s has no tmpfs at %s, and crannog writes secrets nowhere else", t.branch, secretsDirInProxy)
		}
	}
	var names []string
	for _, u := range uses {
		v, found, err := m.Keychain.Get(u.Used.Service(), u.Name)
		if err != nil {
			return err
		}
		if !found {
			continue
		}
		o := runtime.ExecOptions{Stdin: strings.NewReader(v)}
		if _, err := m.exec(t.names.Proxy, o, "sh", "-c", writeSecretScript, "sh", secretsDirInProxy, u.Name); err != nil {
			return fmt.Errorf("giving the proxy of the crannog of %s the secret %s: %w", t.branch, u.Name, err)
		}
		names = append(names, u.Name)
	}
	args := append([]string{"sh", "-c", pruneSecretsScript, "sh", secretsDirInProxy}, names...)
	if _, err := m.exec(t.names.Proxy, runtime.ExecOptions{}, args...); err != nil {
		return fmt.Errorf("removing old secrets from the proxy of the crannog of %s: %w", t.branch, err)
	}
	if err := m.reloadProxy(t); err != nil {
		return fmt.Errorf("reloading the proxy of the crannog of %s with its secrets: %w", t.branch, err)
	}
	return nil
}

// refreshSecrets gives a crannog's proxy its secrets again if it runs,
// for crannog apply. The caller holds the crannog's lock.
func (m *Manager) refreshSecrets(t *target) error {
	exists, err := m.keychainExists()
	if err != nil || !exists {
		return err
	}
	st, err := m.status(t.names)
	if err != nil || !st.proxyRunning() {
		return err
	}
	if err := m.syncSecrets(t); err != nil {
		return err
	}
	m.UI.Done("Gave the proxy its secrets")
	return nil
}

// deleteCrannogSecrets deletes the secrets of a crannog's own level, for
// crannog destroy. The caller holds the crannog's lock.
func (m *Manager) deleteCrannogSecrets(t *target) error {
	ok, err := m.openKeychain(false)
	if err != nil || !ok {
		return err
	}
	items, err := m.secretItems()
	if err != nil {
		return err
	}
	l := secret.CrannogLevel(t.repoID, t.names.Slug)
	var errs []error
	for _, it := range items {
		if it.Level == l {
			errs = append(errs, m.Keychain.Delete(l.Service(), it.Name))
		}
	}
	return errors.Join(errs...)
}

// needRepo returns why there is no repository, if there is none.
func (m *Manager) needRepo() error {
	if m.Repo == nil {
		if m.repoErr != nil {
			return m.repoErr
		}
		return errors.New("not in a git repository")
	}
	return nil
}

// scope is the level a crannog secret command works on, with how to name
// it in messages.
type scope struct {
	level secret.Level
	// where completes "<name> is set …": "globally", "for <repo>" or
	// "for the crannog of <branch>".
	where string
	// label describes the level in the keychain item's label.
	label string
}

// scopeOf returns the scope of a level kind. For a crannog, branchArg
// names its start branch, by default the checked-out one; with existing,
// its host directory must exist.
func (m *Manager) scopeOf(kind secret.Kind, branchArg string, existing bool) (scope, error) {
	switch kind {
	case secret.Repository:
		if err := m.needRepo(); err != nil {
			return scope{}, err
		}
		repo := m.repoDisplay(m.Repo.ID)
		return scope{level: secret.RepositoryLevel(m.Repo.ID), where: "for " + repo, label: repo}, nil
	case secret.Crannog:
		if err := m.needRepo(); err != nil {
			return scope{}, err
		}
		var t *target
		var err error
		if existing {
			t, err = m.crannogOf(branchArg)
		} else {
			t, err = m.branchTarget(branchArg)
		}
		if err != nil {
			return scope{}, err
		}
		return scope{
			level: secret.CrannogLevel(m.Repo.ID, t.names.Slug),
			where: "for the crannog of " + t.branch,
			label: m.repoDisplay(m.Repo.ID) + ", " + t.branch,
		}, nil
	default:
		return scope{level: secret.GlobalLevel(), where: "globally"}, nil
	}
}

// branchTarget returns the crannog of a start branch, by default the
// checked-out one, whether it exists or not.
func (m *Manager) branchTarget(branchArg string) (*target, error) {
	branch := branchArg
	if branch == "" {
		b, err := m.Repo.CurrentBranch()
		if err != nil {
			return nil, err
		}
		branch = b
	}
	return m.target(branch)
}

// SetSecret sets the secret name on the level of kind (crannog secret
// set); for a crannog, branchArg names its start branch. value reads the
// value once every check passed. The running proxies that use the level
// for the name get the new value.
func (m *Manager) SetSecret(name string, kind secret.Kind, branchArg string, value func() (string, error)) error {
	if err := secret.CheckName(name); err != nil {
		return err
	}
	sc, err := m.scopeOf(kind, branchArg, true)
	if err != nil {
		return err
	}
	if kind != secret.Global {
		if err := m.recordPath(); err != nil {
			return err
		}
	}
	if _, err := m.openKeychain(true); err != nil {
		return err
	}
	v, err := value()
	if err != nil {
		return err
	}
	if v == "" {
		return errors.New("the value is empty")
	}
	if len(v) > maxSecretSize {
		return fmt.Errorf("the value is larger than %d bytes, the most crannog's keychain takes", maxSecretSize)
	}
	before, err := m.secretItems()
	if err != nil {
		return err
	}
	label := name
	if sc.label != "" {
		label = name + " (" + sc.label + ")"
	}
	if err := m.Keychain.Set(sc.level.Service(), name, labelText(label), v); err != nil {
		return err
	}
	m.UI.Done("%s is set %s", ui.Bold(name), sc.where)
	after, err := m.secretItems()
	if err != nil {
		return err
	}
	m.printOverrides(name, sc.level, after)
	m.printSecretEnvHint(name)
	return m.propagate(name, []secret.Level{sc.level}, before, after)
}

// labelText keeps control characters, which security -i cannot carry, out
// of a label, and shortens it to maxLabelSize bytes.
func labelText(s string) string {
	s = strings.Map(func(r rune) rune {
		if keychain.Unquotable(r) {
			return '?'
		}
		return r
	}, strings.ToValidUTF8(s, "?"))
	for len(s) > maxLabelSize {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}

// printOverrides lists the more specific levels that hide a secret just
// set on level.
func (m *Manager) printOverrides(name string, level secret.Level, items []secret.Item) {
	var lines []string
	for _, it := range items {
		if it.Name != name || it.Level.Kind <= level.Kind {
			continue
		}
		if level.Kind == secret.Repository && it.Level.RepoID != level.RepoID {
			continue
		}
		where, _ := m.levelDisplay(it.Level)
		lines = append(lines, fmt.Sprintf("%s (%s)", where, it.Level.Kind))
	}
	if len(lines) == 0 {
		return
	}
	sort.Strings(lines)
	m.UI.Warn("Overridden in")
	m.UI.Items(lines...)
}

// UnsetSecret deletes the secret name from the levels of kinds (crannog
// secret unset); for a crannog, branchArg names its start branch. Without
// kinds it unsets it everywhere here: globally, in the current
// repository and in the crannog of the branch. The running proxies that
// used one of the levels for the name are updated.
func (m *Manager) UnsetSecret(name string, kinds []secret.Kind, branchArg string) error {
	if err := secret.CheckName(name); err != nil {
		return err
	}
	var scopes []scope
	if len(kinds) == 0 {
		if branchArg != "" {
			// A branch names a crannog: without a repository, there is none.
			if err := m.needRepo(); err != nil {
				return err
			}
		}
		scopes = append(scopes, scope{level: secret.GlobalLevel(), where: "globally"})
		if m.Repo != nil {
			for _, k := range []secret.Kind{secret.Repository, secret.Crannog} {
				sc, err := m.scopeOf(k, branchArg, false)
				if errors.Is(err, repository.ErrDetached) && branchArg == "" {
					continue
				}
				if err != nil {
					return err
				}
				scopes = append(scopes, sc)
			}
		}
	} else {
		for _, k := range kinds {
			sc, err := m.scopeOf(k, branchArg, false)
			if err != nil {
				return err
			}
			scopes = append(scopes, sc)
		}
	}

	ok, err := m.openKeychain(false)
	if err != nil {
		return err
	}
	var before []secret.Item
	if ok {
		if before, err = m.secretItems(); err != nil {
			return err
		}
	}
	var removed []secret.Level
	var where, notWhere []string
	var errs []error
	for _, sc := range scopes {
		if !slices.Contains(before, secret.Item{Level: sc.level, Name: name}) {
			notWhere = append(notWhere, sc.where)
			continue
		}
		// The levels unset before a failure still reach the proxies.
		if err := m.Keychain.Delete(sc.level.Service(), name); err != nil {
			errs = append(errs, err)
			continue
		}
		removed = append(removed, sc.level)
		where = append(where, sc.where)
	}
	if len(removed) == 0 {
		if len(errs) > 0 {
			return errors.Join(errs...)
		}
		return fmt.Errorf("%s is not set %s", name, joinList(notWhere, "or"))
	}
	m.UI.Done("%s is unset %s", ui.Bold(name), joinList(where, "and"))
	after, err := m.secretItems()
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	m.printFallback(name, removed, after)
	m.printSecretEnvHint(name)
	return errors.Join(append(errs, m.propagate(name, removed, before, after))...)
}

// printFallback says which level replaces the most specific level
// unset.
func (m *Manager) printFallback(name string, removed []secret.Level, items []secret.Item) {
	narrowest := removed[0]
	for _, l := range removed {
		if l.Kind > narrowest.Kind {
			narrowest = l
		}
	}
	switch narrowest.Kind {
	case secret.Crannog:
		branch, _ := newHostDir(m.CrannogHome, narrowest.RepoID, narrowest.Slug).Branch()
		if l, ok := secret.UsedLevel(items, name, narrowest.RepoID, narrowest.Slug); ok && branch != "" {
			m.UI.Info("The crannog of %s now uses %s", ui.Branch(branch), m.secretOf(name, l))
		}
	case secret.Repository:
		if l, ok := secret.UsedLevel(items, name, narrowest.RepoID, ""); ok {
			m.UI.Info("The crannogs of %s now use %s", m.repoDisplay(narrowest.RepoID), m.secretOf(name, l))
		}
	}
}

// secretOf names a secret on a level: "the global x" or "x of <repo>".
func (m *Manager) secretOf(name string, l secret.Level) string {
	if l.Kind == secret.Global {
		return "the global " + name
	}
	return name + " of " + m.repoDisplay(l.RepoID)
}

// joinList joins parts as in "a, b and c", with conj for "and".
func joinList(parts []string, conj string) string {
	if len(parts) <= 1 {
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " " + conj + " " + parts[len(parts)-1]
}

// crannogRef is a crannog of any repository, found by its host directory.
type crannogRef struct {
	repoID string
	slug   string
}

// allCrannogs returns the crannogs of all repositories.
func (m *Manager) allCrannogs() ([]crannogRef, error) {
	ids, err := m.repositoryIDs()
	if err != nil {
		return nil, err
	}
	var out []crannogRef
	for _, id := range ids {
		slugs, err := m.hostDirSlugs(id)
		if err != nil {
			return nil, err
		}
		for _, sl := range slugs {
			out = append(out, crannogRef{repoID: id, slug: sl})
		}
	}
	return out, nil
}

// repositoryIDs returns the ids of the repositories crannog has state of.
func (m *Manager) repositoryIDs() ([]string, error) {
	r, err := m.CrannogHome.OpenDir("repositories", false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer r.Close()
	entries, err := fs.ReadDir(r.FS(), ".")
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() && repository.ValidID(e.Name()) {
			ids = append(ids, e.Name())
		}
	}
	return ids, nil
}

// propagate gives the new secrets to the running proxies whose use of the
// secret name came from or comes from one of the changed levels.
func (m *Manager) propagate(name string, changed []secret.Level, before, after []secret.Item) error {
	refs, err := m.allCrannogs()
	if err != nil {
		return err
	}
	containers, err := m.list(naming.RuntimePrefix)
	if err != nil {
		return err
	}
	running := map[string]bool{}
	for _, c := range containers {
		running[c.Name] = c.State == runtime.StateRunning
	}
	var updated []string
	var errs []error
	for _, c := range refs {
		n := naming.New(c.repoID[:8], c.slug)
		if !running[n.Proxy] {
			continue
		}
		b, bok := secret.UsedLevel(before, name, c.repoID, c.slug)
		a, aok := secret.UsedLevel(after, name, c.repoID, c.slug)
		if !(bok && slices.Contains(changed, b)) && !(aok && slices.Contains(changed, a)) {
			continue
		}
		where, err := m.updateProxy(c, n)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if where != "" {
			updated = append(updated, where)
		}
	}
	if len(updated) > 0 {
		sort.Strings(updated)
		m.UI.Done("Updated the running %s", pluralWord(len(updated), "proxy", "proxies"))
		m.UI.Items(updated...)
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("not every running proxy could be updated; crannog apply in their repositories gives them their secrets: %w", err)
	}
	return nil
}

// updateProxy gives one crannog's running proxy its secrets under the
// crannog's lock. It returns how to name the crannog, or "" if its proxy
// stopped meanwhile.
func (m *Manager) updateProxy(c crannogRef, n naming.Names) (string, error) {
	d := newHostDir(m.CrannogHome, c.repoID, c.slug)
	branch, err := d.Branch()
	if err != nil {
		return "", err
	}
	t := &target{branch: branch, repoID: c.repoID, names: n, dir: d}
	lock, err := d.lockExisting(m.waiting(t))
	// Destroyed meanwhile, or checked out again: a new proxy reads the
	// keychain when it starts.
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, session.ErrReplaced) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer lock.Unlock()
	st, err := m.status(n)
	if err != nil || !st.proxyRunning() {
		return "", err
	}
	if err := m.syncSecrets(t); err != nil {
		return "", err
	}
	return m.repoDisplay(c.repoID) + ", " + branch, nil
}

func pluralWord(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// SecretUse is a secret as crannog secret list shows it: the level a
// crannog uses and the levels that one hides.
type SecretUse struct {
	Name string
	Used secret.Kind
	Also []secret.Kind
}

// Secrets returns the secrets that apply here, sorted by name (crannog
// secret list): global ones, those of the current repository and those of
// a crannog. With crannogGiven, the crannog of branchArg, which must exist;
// otherwise the crannog of the checked-out branch, if it exists. It also
// returns the names of secrets kept for repositories or crannogs that no
// longer exist.
func (m *Manager) Secrets(branchArg string, crannogGiven bool) ([]SecretUse, []string, error) {
	id, sl := "", ""
	if crannogGiven {
		if err := m.needRepo(); err != nil {
			return nil, nil, err
		}
		t, err := m.crannogOf(branchArg)
		if err != nil {
			return nil, nil, err
		}
		id, sl = m.Repo.ID, t.names.Slug
	} else if m.Repo != nil {
		id = m.Repo.ID
		if t, err := m.branchTarget(""); err == nil {
			if ok, err := t.dir.exists(); err == nil && ok {
				sl = t.names.Slug
			}
		}
	}
	ok, err := m.openKeychain(false)
	if err != nil || !ok {
		return nil, nil, err
	}
	items, err := m.secretItems()
	if err != nil {
		return nil, nil, err
	}
	var uses []SecretUse
	for _, u := range secret.Resolve(items, id, sl) {
		su := SecretUse{Name: u.Name, Used: u.Used.Kind}
		for _, o := range u.Other {
			su.Also = append(su.Also, o.Kind)
		}
		uses = append(uses, su)
	}
	var orphaned []string
	for _, it := range items {
		if _, found := m.levelDisplay(it.Level); !found && !slices.Contains(orphaned, it.Name) {
			orphaned = append(orphaned, it.Name)
		}
	}
	sort.Strings(orphaned)
	return uses, orphaned, nil
}

// SecretPlace is where a secret is set, for crannog secret list <name>.
type SecretPlace struct {
	Kind secret.Kind
	// Where names the repository, and the crannog's branch; "" for global.
	Where string
	// Missing tells that the repository or crannog no longer exists.
	Missing bool
}

// SecretPlaces returns where the secret name is set, in all repositories
// and crannogs.
func (m *Manager) SecretPlaces(name string) ([]SecretPlace, error) {
	if err := secret.CheckName(name); err != nil {
		return nil, err
	}
	ok, err := m.openKeychain(false)
	if err != nil {
		return nil, err
	}
	var items []secret.Item
	if ok {
		if items, err = m.secretItems(); err != nil {
			return nil, err
		}
	}
	var places []SecretPlace
	for _, it := range items {
		if it.Name != name {
			continue
		}
		p := SecretPlace{Kind: it.Level.Kind}
		if it.Level.Kind != secret.Global {
			var found bool
			p.Where, found = m.levelDisplay(it.Level)
			p.Missing = !found
		}
		places = append(places, p)
	}
	if len(places) == 0 {
		return nil, fmt.Errorf("%s is not set", name)
	}
	sort.SliceStable(places, func(i, j int) bool {
		if places[i].Kind != places[j].Kind {
			return places[i].Kind < places[j].Kind
		}
		return places[i].Where < places[j].Where
	})
	return places, nil
}

// SecretNames returns the names of all secrets, sorted, for shell
// completion. Without crannog's keychain there are none.
func (m *Manager) SecretNames() ([]string, error) {
	ok, err := m.openKeychain(false)
	if err != nil || !ok {
		return nil, err
	}
	items, err := m.secretItems()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, it := range items {
		if !slices.Contains(names, it.Name) {
			names = append(names, it.Name)
		}
	}
	sort.Strings(names)
	return names, nil
}

// levelDisplay names the repository, and the crannog's branch, of a
// level, and reports whether they still exist. A global level has no
// name.
func (m *Manager) levelDisplay(l secret.Level) (string, bool) {
	switch l.Kind {
	case secret.Repository:
		return m.repoDisplay(l.RepoID), m.repoExists(l.RepoID)
	case secret.Crannog:
		repo := m.repoDisplay(l.RepoID)
		branch, err := newHostDir(m.CrannogHome, l.RepoID, l.Slug).Branch()
		if err != nil || branch == "" {
			return repo + ", " + l.Slug, false
		}
		return repo + ", " + branch, m.repoExists(l.RepoID)
	default:
		return "", true
	}
}

// repoCommonDir returns the git common dir recorded for a repository id,
// or "".
func (m *Manager) repoCommonDir(id string) string {
	if m.Repo != nil && m.Repo.ID == id {
		return m.Repo.CommonDir
	}
	r, err := m.CrannogHome.OpenDir(home.RepositoryPath(id), false)
	if err != nil {
		return ""
	}
	defer r.Close()
	data, err := r.ReadFile(home.PathFile)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(string(data), "\n")
}

// repoExists reports whether the repository of an id is still where it
// was recorded.
func (m *Manager) repoExists(id string) bool {
	dir := m.repoCommonDir(id)
	if dir == "" {
		return false
	}
	// A read-only check outside the anchors (ADR 0013).
	_, err := os.Stat(dir)
	return err == nil
}

// repoDisplay names a repository by its directory, with ~ for the home
// directory, or by its id if crannog has no path of it.
func (m *Manager) repoDisplay(id string) string {
	dir := m.repoCommonDir(id)
	if dir == "" {
		return "repository " + id[:8]
	}
	if filepath.Base(dir) == ".git" {
		dir = filepath.Dir(dir)
	}
	if m.UserHome != "" {
		if rel, err := filepath.Rel(m.UserHome, dir); err == nil && filepath.IsLocal(rel) {
			return filepath.Join("~", rel)
		}
	}
	return dir
}
