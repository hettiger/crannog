package crannog

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/home"
	"github.com/hettiger/crannog/internal/keychain"
	"github.com/hettiger/crannog/internal/runtime"
	"github.com/hettiger/crannog/internal/secret"
	"github.com/hettiger/crannog/internal/setup"
	"github.com/hettiger/crannog/internal/testfs"
	"github.com/hettiger/crannog/internal/testgit"
	"github.com/hettiger/crannog/internal/ui"
)

const otherRepoID = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"

// value returns a value function for SetSecret that records whether it
// was called.
func value(v string, called *bool) func() (string, error) {
	return func() (string, error) {
		*called = true
		return v, nil
	}
}

// set sets a secret through SetSecret.
func (f *fixture) set(name string, kind secret.Kind, branch, v string) {
	f.t.Helper()
	var called bool
	require.NoError(f.t, f.m.SetSecret(name, kind, branch, value(v, &called)), f.out.String())
}

// running starts the containers of a crannog in the fake runtime.
func (f *fixture) running(tg *target) {
	f.rt.containers[tg.names.Proxy].State = runtime.StateRunning
	f.rt.containers[tg.names.Container].State = runtime.StateRunning
}

func (f *fixture) proxySecrets(tg *target) map[string]string {
	return f.rt.secrets[tg.names.Proxy]
}

// A proxy that starts gets the secrets of its crannog, each from the most
// specific level, before the crannog starts.
func TestStartGivesTheProxyItsSecrets(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	tg := f.existing("main", defaultSetup(t))
	f.existing("feature/x", defaultSetup(t))
	f.set("github-token", secret.Global, "", "global-gh")
	f.set("github-token", secret.Repository, "", "repo-gh")
	f.set("npm-token", secret.Global, "", "global-npm")
	f.set("stripe-key", secret.Crannog, "main", "crannog-stripe")
	f.set("other", secret.Crannog, "feature/x", "not for main")
	f.rt.calls = nil

	f.rt.execHook = func(name string, args []string) error {
		if name == tg.names.Proxy && len(args) > 2 && args[2] == pruneSecretsScript {
			assert.Equal(t, runtime.StateStopped, f.rt.containers[tg.names.Container].State, "before the crannog starts")
		}
		return nil
	}
	code, err := f.m.Checkout("", []string{"true"})
	require.NoError(t, err, f.out.String())
	assert.Equal(t, 0, code)
	assert.Equal(t, map[string]string{
		"github-token": "repo-gh",
		"npm-token":    "global-npm",
		"stripe-key":   "crannog-stripe",
	}, f.proxySecrets(tg))
}

// Without crannog's keychain, starting runs nothing for secrets.
func TestStartWithoutKeychain(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	tg := f.existing("main", defaultSetup(t))
	_, err := f.m.Checkout("", []string{"true"})
	require.NoError(t, err, f.out.String())
	assert.Nil(t, f.proxySecrets(tg))
	for _, c := range f.rt.calls {
		assert.NotContains(t, c, pruneSecretsScript)
	}
	assert.Equal(t, 0, f.kc.created)
}

func TestSetSecretCreatesTheKeychain(t *testing.T) {
	f := newFixture(t)
	f.set("github-token", secret.Global, "", "v1")
	assert.Equal(t, 1, f.kc.created)
	info, err := f.m.CrannogHome.Root.Lstat(home.Secrets)
	require.NoError(t, err)
	assert.Equal(t, fs.ModeDir|0o700, info.Mode(), "readable by the user only")
	assert.Contains(t, f.out.String(), "Created crannog's keychain "+f.m.CrannogHome.Abs(home.SecretsKeychain)+"; its password is kept in your login keychain\n")
	assert.Contains(t, f.out.String(), "✓ github-token is set globally\n")
	assert.Equal(t, "v1", f.kc.items[keychain.Item{Service: "crannog global", Account: "github-token"}])

	f.out.Reset()
	f.set("github-token", secret.Global, "", "v2")
	assert.Equal(t, 1, f.kc.created, "created once")
	assert.NotContains(t, f.out.String(), "Created")
	assert.Equal(t, "v2", f.kc.items[keychain.Item{Service: "crannog global", Account: "github-token"}])
}

// Every check runs before the value is read.
func TestSetSecretChecksBeforeReadingTheValue(t *testing.T) {
	f := newFixture(t)
	var called bool
	assert.ErrorContains(t, f.m.SetSecret("../x", secret.Global, "", value("v", &called)), "cannot name a secret")
	assert.ErrorContains(t, f.m.SetSecret("x", secret.Crannog, "main", value("v", &called)), "there is no crannog for main")
	f.kc.noLogin = true
	assert.ErrorIs(t, f.m.SetSecret("x", secret.Global, "", value("v", &called)), keychain.ErrNoLoginItem)
	assert.False(t, called)

	f.kc.noLogin = false
	assert.EqualError(t, f.m.SetSecret("x", secret.Global, "", value("", &called)), "the value is empty")
	assert.True(t, called)
	assert.Empty(t, f.kc.items)

	m := *f.m
	m.Repo = nil
	m.repoErr = errors.New("not in a git worktree: x")
	assert.EqualError(t, m.SetSecret("x", secret.Repository, "", value("v", &called)), "not in a git worktree: x")
	require.NoError(t, m.SetSecret("x", secret.Global, "", value("v", &called)), "global works outside a repository")
}

func TestSetSecretLevels(t *testing.T) {
	f := newFixture(t)
	f.existing("main", defaultSetup(t))
	repo := f.m.repoDisplay(f.m.Repo.ID)

	f.set("a", secret.Repository, "", "r")
	assert.Contains(t, f.out.String(), "✓ a is set for "+repo+"\n")
	f.set("a", secret.Crannog, "", "c")
	assert.Contains(t, f.out.String(), "✓ a is set for the crannog of main\n")

	tg := f.target("main")
	assert.Equal(t, "r", f.kc.items[keychain.Item{Service: secret.RepositoryLevel(f.m.Repo.ID).Service(), Account: "a"}])
	assert.Equal(t, "c", f.kc.items[keychain.Item{Service: secret.CrannogLevel(f.m.Repo.ID, tg.names.Slug).Service(), Account: "a"}])
	assert.Equal(t, "a ("+repo+", main)", f.kc.labels[keychain.Item{Service: secret.CrannogLevel(f.m.Repo.ID, tg.names.Slug).Service(), Account: "a"}])
	assert.Equal(t, f.m.Repo.CommonDir+"\n", testfs.ReadFile(t, f.m.CrannogHome.Root, filepath.Join(home.RepositoryPath(f.m.Repo.ID), home.PathFile)),
		"the repository's path is recorded, to name it later")
}

// A secret set globally reaches the running proxies that use the global
// level, not those a more specific level overrides, and says where.
func TestSetSecretUpdatesRunningProxies(t *testing.T) {
	f := newFixture(t)
	main := f.existing("main", defaultSetup(t))
	feature := f.existing("feature/x", defaultSetup(t))
	stopped := f.existing("stopped", defaultSetup(t))
	f.set("github-token", secret.Crannog, "main", "main-gh")
	f.running(main)
	f.running(feature)
	f.out.Reset()

	f.set("github-token", secret.Global, "", "global-gh")
	repo := f.m.repoDisplay(f.m.Repo.ID)
	assert.Contains(t, f.out.String(), "! Overridden in\n    "+repo+", main (crannog)\n")
	assert.Contains(t, f.out.String(), "✓ Updated the running proxy\n    "+repo+", feature/x\n")
	assert.Equal(t, map[string]string{"github-token": "global-gh"}, f.proxySecrets(feature))
	assert.Nil(t, f.proxySecrets(main), "main uses its own level")
	assert.Nil(t, f.proxySecrets(stopped), "a stopped proxy gets its secrets when it starts")
}

func TestUnsetSecret(t *testing.T) {
	f := newFixture(t)
	main := f.existing("main", defaultSetup(t))
	f.set("github-token", secret.Global, "", "global-gh")
	f.set("github-token", secret.Repository, "", "repo-gh")
	f.running(main)
	f.out.Reset()
	repo := f.m.repoDisplay(f.m.Repo.ID)

	require.NoError(t, f.m.UnsetSecret("github-token", []secret.Kind{secret.Repository}, ""))
	assert.Contains(t, f.out.String(), "✓ github-token is unset for "+repo+"\nThe crannogs of "+repo+" now use the global github-token\n")
	assert.Equal(t, map[string]string{"github-token": "global-gh"}, f.proxySecrets(main))

	assert.EqualError(t, f.m.UnsetSecret("github-token", []secret.Kind{secret.Repository}, ""), "github-token is not set for "+repo)

	// Everywhere here: global, the repository and the crannog.
	f.set("github-token", secret.Crannog, "", "main-gh")
	f.out.Reset()
	require.NoError(t, f.m.UnsetSecret("github-token", nil, ""))
	assert.Contains(t, f.out.String(), "✓ github-token is unset globally and for the crannog of main\n")
	assert.Empty(t, f.kc.items)
	assert.Empty(t, f.proxySecrets(main))
	assert.EqualError(t, f.m.UnsetSecret("github-token", nil, ""),
		"github-token is not set globally, for "+repo+" or for the crannog of main")
}

func TestSecretsList(t *testing.T) {
	f := newFixture(t)
	f.existing("main", defaultSetup(t))
	f.existing("feature/x", defaultSetup(t))
	uses, orphaned, err := f.m.Secrets("", false)
	require.NoError(t, err)
	assert.Empty(t, uses, "no keychain, no secrets")
	assert.Empty(t, orphaned)

	f.set("github-token", secret.Global, "", "g")
	f.set("github-token", secret.Repository, "", "r")
	f.set("github-token", secret.Crannog, "", "c")
	f.set("npm-token", secret.Global, "", "n")
	f.set("stripe-key", secret.Repository, "", "s")
	f.set("x-only", secret.Crannog, "feature/x", "x")
	// A repository crannog no longer knows of.
	require.NoError(t, f.kc.Set(secret.RepositoryLevel(otherRepoID).Service(), "lost", "lost", "v"))

	uses, orphaned, err = f.m.Secrets("", false)
	require.NoError(t, err)
	assert.Equal(t, []SecretUse{
		{Name: "github-token", Used: secret.Crannog, Also: []secret.Kind{secret.Repository, secret.Global}},
		{Name: "npm-token", Used: secret.Global},
		{Name: "stripe-key", Used: secret.Repository},
	}, uses)
	assert.Equal(t, []string{"lost"}, orphaned)

	uses, _, err = f.m.Secrets("feature/x", true)
	require.NoError(t, err)
	assert.Equal(t, []SecretUse{
		{Name: "github-token", Used: secret.Repository, Also: []secret.Kind{secret.Global}},
		{Name: "npm-token", Used: secret.Global},
		{Name: "stripe-key", Used: secret.Repository},
		{Name: "x-only", Used: secret.Crannog},
	}, uses)

	_, _, err = f.m.Secrets("nope", true)
	assert.ErrorContains(t, err, "there is no crannog for nope")
}

func TestSecretPlaces(t *testing.T) {
	f := newFixture(t)
	f.existing("main", defaultSetup(t))
	f.set("github-token", secret.Crannog, "main", "c")
	f.set("github-token", secret.Global, "", "g")
	f.set("github-token", secret.Repository, "", "r")
	require.NoError(t, f.kc.Set(secret.RepositoryLevel(otherRepoID).Service(), "github-token", "x", "v"))
	repo := f.m.repoDisplay(f.m.Repo.ID)

	places, err := f.m.SecretPlaces("github-token")
	require.NoError(t, err)
	assert.Equal(t, []SecretPlace{
		{Kind: secret.Global},
		{Kind: secret.Repository, Where: repo},
		{Kind: secret.Repository, Where: "repository fedcba98", Missing: true},
		{Kind: secret.Crannog, Where: repo + ", main"},
	}, places)

	_, err = f.m.SecretPlaces("nope")
	assert.EqualError(t, err, "nope is not set")
}

// destroy deletes the crannog's own secrets, not those of other levels.
func TestDestroyDeletesTheCrannogSecrets(t *testing.T) {
	f := newFixture(t)
	f.existing("main", defaultSetup(t))
	f.existing("feature/x", defaultSetup(t))
	f.set("a", secret.Crannog, "main", "main-a")
	f.set("a", secret.Crannog, "feature/x", "x-a")
	f.set("a", secret.Repository, "", "r")
	f.m.UI.Yes = true

	require.NoError(t, f.m.Destroy("main"), f.out.String())
	assert.Len(t, f.kc.items, 2, "feature/x and the repository keep theirs")
	names, err := f.m.SecretNames()
	require.NoError(t, err)
	assert.Equal(t, []string{"a"}, names)
	_, ok := f.kc.items[keychain.Item{Service: secret.CrannogLevel(f.m.Repo.ID, f.target("main").names.Slug).Service(), Account: "a"}]
	assert.False(t, ok)
}

// Ctrl-C during a step lets it finish, and what belongs to it: a stop
// removes the remote, destroy the secrets and the host directory.
// Self-repair and destroy end with the interrupt.
func TestInterruptedStepsFinish(t *testing.T) {
	f := newFixture(t)
	idle := f.existing("main", defaultSetup(t))
	f.rt.containers[idle.names.Proxy].State = runtime.StateRunning
	f.rt.containers[idle.names.Container].State = runtime.StateRunning
	require.NoError(t, f.m.addRemote(idle.names))
	f.set("a", secret.Crannog, "main", "main-a")
	f.prompt.terminal, f.prompt.interrupt = true, true
	f.m.UI.Yes = true

	assert.ErrorIs(t, f.m.SelfRepair(), ui.ErrInterrupted)
	assert.Equal(t, runtime.StateStopped, f.rt.containers[idle.names.Container].State)
	assert.Empty(t, testgit.Git(t, f.dir, "remote"), "the stopped crannog's remote is gone")

	assert.ErrorIs(t, f.m.Destroy("main"), ui.ErrInterrupted)
	assert.Empty(t, f.kc.items, "the crannog's secrets went with it")
	exists, err := idle.dir.exists()
	require.NoError(t, err)
	assert.False(t, exists, "host directory removed")
}

// crannog writes secrets only into a tmpfs.
func TestProxyWithoutTmpfs(t *testing.T) {
	f := newFixture(t)
	tg := f.existing("main", defaultSetup(t))
	assert.Equal(t, []string{secretsDirInProxy}, f.rt.specs[tg.names.Proxy].Tmpfs, "the proxy is created with one")
	spec := f.rt.specs[tg.names.Proxy]
	spec.Tmpfs = nil
	f.rt.specs[tg.names.Proxy] = spec
	f.running(tg)

	var called bool
	err := f.m.SetSecret("a", secret.Global, "", value("v", &called))
	assert.ErrorContains(t, err, "not every running proxy could be updated")
	assert.ErrorContains(t, err, "the proxy of the crannog of main has no tmpfs at /run/secrets, and crannog writes secrets nowhere else")
	assert.Nil(t, f.proxySecrets(tg))
	assert.Equal(t, "v", f.kc.items[keychain.Item{Service: "crannog global", Account: "a"}], "the secret is set anyway")
}

// apply gives a running proxy its secrets again.
func TestApplyGivesTheProxyItsSecrets(t *testing.T) {
	f := newFixture(t)
	tg := f.existing("main", defaultSetup(t))
	f.set("a", secret.Global, "", "v")
	f.running(tg)
	// A running session keeps self-repair from stopping the crannog.
	sess, _, err := tg.dir.registerSession("true", false)
	require.NoError(t, err)
	defer sess.Unlock()
	delete(f.rt.secrets, tg.names.Proxy)

	require.NoError(t, f.m.Apply(""))
	assert.Contains(t, f.out.String(), "is up to date")
	assert.Contains(t, f.out.String(), "✓ Gave the proxy its secrets\n")
	assert.Equal(t, map[string]string{"a": "v"}, f.proxySecrets(tg))
}

func TestRepoDisplay(t *testing.T) {
	f := newFixture(t)
	assert.Equal(t, "repository fedcba98", f.m.repoDisplay(otherRepoID))
	assert.False(t, f.m.repoExists(otherRepoID))
	assert.True(t, f.m.repoExists(f.m.Repo.ID))

	r, err := f.m.CrannogHome.OpenDir(home.RepositoryPath(otherRepoID), true)
	require.NoError(t, err)
	defer r.Close()
	testfs.WriteFile(t, r, home.PathFile, filepath.Join(f.m.UserHome, "code", "shop", ".git")+"\n", 0o644)
	assert.Equal(t, filepath.Join("~", "code", "shop"), f.m.repoDisplay(otherRepoID))
	assert.False(t, f.m.repoExists(otherRepoID), "the recorded directory is gone")
}

// inOtherRepo returns a crannog of branch in another repository, created
// like existing.
func (f *fixture) inOtherRepo(branch string) *target {
	f.t.Helper()
	saved := f.m
	defer func() { f.m = saved }()
	m := *f.m
	repo := *f.m.Repo
	repo.ID = otherRepoID
	m.Repo = &repo
	f.m = &m
	return f.existing(branch, defaultSetup(f.t))
}

// A global secret reaches running proxies in every repository; a
// repository's secret only those of that repository.
func TestSecretsReachOtherRepositories(t *testing.T) {
	f := newFixture(t)
	main := f.existing("main", defaultSetup(t))
	other := f.inOtherRepo("main")
	f.running(main)
	f.running(other)
	repo := f.m.repoDisplay(f.m.Repo.ID)

	f.set("a", secret.Global, "", "g")
	assert.Contains(t, f.out.String(), "✓ Updated the running proxies\n    "+repo+", main\n    repository fedcba98, main\n")
	assert.Equal(t, map[string]string{"a": "g"}, f.proxySecrets(other))

	// A crannog of the other repository does not override this one.
	require.NoError(t, f.kc.Set(secret.CrannogLevel(otherRepoID, other.names.Slug).Service(), "a", "a", "c"))
	f.out.Reset()
	f.set("a", secret.Repository, "", "r")
	assert.NotContains(t, f.out.String(), "Overridden in")
	assert.Contains(t, f.out.String(), "✓ Updated the running proxy\n    "+repo+", main\n")
	assert.Equal(t, map[string]string{"a": "r"}, f.proxySecrets(main))
	assert.Equal(t, map[string]string{"a": "g"}, f.proxySecrets(other), "the other repository's proxy is left alone")
}

func TestUnsetSecretFallsBackToTheRepository(t *testing.T) {
	f := newFixture(t)
	main := f.existing("main", defaultSetup(t))
	f.set("a", secret.Repository, "", "r")
	f.set("a", secret.Crannog, "", "c")
	f.running(main)
	f.out.Reset()
	repo := f.m.repoDisplay(f.m.Repo.ID)

	require.NoError(t, f.m.UnsetSecret("a", []secret.Kind{secret.Crannog}, ""))
	assert.Contains(t, f.out.String(), "✓ a is unset for the crannog of main\nThe crannog of main now uses a of "+repo+"\n")
	assert.Equal(t, map[string]string{"a": "r"}, f.proxySecrets(main))
}

// unset -c needs no existing crannog: the secrets of a destroyed one can
// still be removed.
func TestUnsetSecretOfAGoneCrannog(t *testing.T) {
	f := newFixture(t)
	main := f.existing("main", defaultSetup(t))
	f.set("a", secret.Crannog, "main", "c")
	require.NoError(t, main.dir.removeAll())

	require.NoError(t, f.m.UnsetSecret("a", []secret.Kind{secret.Crannog}, "main"))
	assert.Empty(t, f.kc.items)
}

// A level that cannot be deleted does not keep the others from being
// unset, and from reaching the proxies.
func TestUnsetSecretGoesOnAfterAFailure(t *testing.T) {
	f := newFixture(t)
	main := f.existing("main", defaultSetup(t))
	f.set("a", secret.Global, "", "g")
	f.set("a", secret.Repository, "", "r")
	f.set("a", secret.Crannog, "", "c")
	f.running(main)
	f.kc.deleteFails = map[string]bool{secret.RepositoryLevel(f.m.Repo.ID).Service(): true}
	f.out.Reset()

	err := f.m.UnsetSecret("a", nil, "")
	assert.ErrorContains(t, err, "cannot be deleted")
	assert.Contains(t, f.out.String(), "✓ a is unset globally and for the crannog of main\n")
	assert.Equal(t, map[string]string{"a": "r"}, f.proxySecrets(main))
}

// Outside a repository, only the global level is there.
func TestSecretsOutsideARepository(t *testing.T) {
	f := newFixture(t)
	f.existing("main", defaultSetup(t))
	f.set("a", secret.Global, "", "g")
	f.set("b", secret.Repository, "", "r")
	m := *f.m
	m.Repo = nil
	m.repoErr = errors.New("not in a git worktree: x")

	uses, _, err := m.Secrets("", false)
	require.NoError(t, err)
	assert.Equal(t, []SecretUse{{Name: "a", Used: secret.Global}}, uses)
	_, _, err = m.Secrets("main", true)
	assert.EqualError(t, err, "not in a git worktree: x")

	assert.EqualError(t, m.UnsetSecret("a", nil, "main"), "not in a git worktree: x", "a branch needs a repository")
	require.NoError(t, m.UnsetSecret("a", nil, ""))
	assert.Contains(t, f.out.String(), "✓ a is unset globally\n")
	assert.Len(t, f.kc.items, 1, "the repository's b stays")
}

func TestSetSecretValueLimits(t *testing.T) {
	f := newFixture(t)
	var called bool
	assert.EqualError(t, f.m.SetSecret("a", secret.Global, "", value(strings.Repeat("v", maxSecretSize+1), &called)),
		"the value is larger than 1536 bytes, the most crannog's keychain takes")
	assert.EqualError(t, f.m.SetSecret("a", secret.Global, "", func() (string, error) { return "", errors.New("no tty") }), "no tty")
	assert.Empty(t, f.kc.items)
	f.set("a", secret.Global, "", strings.Repeat("v", maxSecretSize))
}

// A label keeps what security -i can carry, within maxLabelSize bytes.
func TestLabelText(t *testing.T) {
	assert.Equal(t, "a (~/code/O'Brien \"x\" \\, feature/?x)", labelText("a (~/code/O'Brien \"x\" \\, feature/\tx)"))
	long := labelText(strings.Repeat("ü", maxLabelSize))
	assert.LessOrEqual(t, len(long), maxLabelSize)
	assert.True(t, utf8.ValidString(long))
}

// A proxy that kept running without its crannog, e.g. after a start that
// ended before its sync, has its secrets once the crannog starts:
// self-repair stops it first.
func TestStartSyncsAProxyLeftRunning(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	tg := f.existing("main", defaultSetup(t))
	f.set("a", secret.Global, "", "g")
	f.rt.containers[tg.names.Proxy].State = runtime.StateRunning

	_, err := f.m.Checkout("", []string{"true"})
	require.NoError(t, err, f.out.String())
	assert.Equal(t, map[string]string{"a": "g"}, f.proxySecrets(tg))
}

// A failing check is not taken for a missing tmpfs.
func TestTmpfsCheckFailure(t *testing.T) {
	f := newFixture(t)
	tg := f.existing("main", defaultSetup(t))
	f.set("a", secret.Global, "", "g")
	f.running(tg)
	f.rt.execHook = func(name string, args []string) error {
		if len(args) > 2 && args[2] == checkTmpfsScript {
			return errors.New("daemon gone")
		}
		return nil
	}
	err := f.m.syncSecrets(tg)
	assert.ErrorContains(t, err, "checking the tmpfs of the proxy of the crannog of main: daemon gone")
	assert.NotContains(t, err.Error(), "no tmpfs")
}

// security follows a symlink: crannog's keychain must be a regular file.
func TestKeychainMustBeARegularFile(t *testing.T) {
	f := newFixture(t)
	require.NoError(t, f.m.CrannogHome.Root.Mkdir(home.Secrets, 0o700))
	require.NoError(t, f.m.CrannogHome.Root.Symlink("elsewhere", home.SecretsKeychain))
	_, err := f.m.SecretNames()
	assert.ErrorContains(t, err, "is not a regular file")
}

// security follows a symlink: the keychain's directory must not be one.
func TestKeychainDirectoryMustNotBeASymlink(t *testing.T) {
	f := newFixture(t)
	require.NoError(t, f.m.CrannogHome.Root.Mkdir("elsewhere", 0o700))
	require.NoError(t, f.m.CrannogHome.Root.Symlink("elsewhere", home.Secrets))
	_, err := f.m.SecretNames()
	assert.ErrorContains(t, err, "is not a directory")
	var called bool
	err = f.m.SetSecret("github-token", secret.Global, "", value("v1", &called))
	assert.ErrorContains(t, err, "is not a directory")
	assert.Equal(t, 0, f.kc.created)
}

// apply leaves a stopped proxy alone.
func TestApplyWithAStoppedProxy(t *testing.T) {
	f := newFixture(t)
	tg := f.existing("main", defaultSetup(t))
	f.set("a", secret.Global, "", "g")
	f.rt.calls = nil
	require.NoError(t, f.m.Apply(""))
	assert.NotContains(t, f.out.String(), "Gave the proxy")
	assert.Nil(t, f.proxySecrets(tg))
	assert.Empty(t, f.rt.callsWith("exec "+tg.names.Proxy))
}

// secretEnvSetup is the default setup with secret_env replaced by block.
func secretEnvSetup(t *testing.T, block string) setup.Setup {
	s := defaultSetup(t)
	cfg := string(s[setup.ConfigFile].Data)
	if start := strings.Index(cfg, "\nsecret_env:\n"); start >= 0 {
		end := strings.Index(cfg[start:], "\nmounts:\n")
		require.Positive(t, end)
		cfg = cfg[:start] + cfg[start+end:]
	}
	return with(s, setup.ConfigFile, cfg+block)
}

const tokenSecretEnv = `secret_env:
  agent-token:
    AGENT_TOKEN: placeholder
  api-key:
    API_KEY: ${API_PLACEHOLDER:-sk-proxy}
`

// secret_env sets a variable only while its secret applies to the
// crannog. Setting or unsetting the secret rebuilds nothing; apply and a
// checkout without running sessions rebuild the crannog with the
// variables, once (ADR 0033).
func TestSecretEnvFollowsTheSecrets(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	s := secretEnvSetup(t, tokenSecretEnv)
	writeSetup(t, f.dir, s)
	tg := f.existing("main", s)
	env := func() string { return strings.Join(f.rt.specs[tg.names.Container].Env, "\n") }
	assert.NotContains(t, env(), "AGENT_TOKEN", "no secret, no variable")

	// A secret without variables changes nothing.
	f.set("github-token", secret.Global, "", "gh")
	f.out.Reset()
	require.NoError(t, f.m.Apply(""))
	assert.Contains(t, f.out.String(), "is up to date")
	assert.Empty(t, f.rt.callsWith("delete"))

	f.out.Reset()
	f.set("agent-token", secret.Global, "", "tok")
	assert.Contains(t, f.out.String(), "✓ agent-token is set globally\n"+
		"Environment variables a setup sets for agent-token take effect with crannog apply\n")
	assert.Empty(t, f.rt.calls, "set rebuilds nothing")

	f.out.Reset()
	require.NoError(t, f.m.Apply(""), f.out.String())
	assert.Contains(t, f.out.String(), "The crannog was created with other values than config.yml gives now, e.g. from your environment or your secrets; it is rebuilt with them")
	assert.Len(t, f.rt.callsWith("delete "+tg.names.Container), 1)
	assert.Contains(t, env(), "AGENT_TOKEN=placeholder")
	assert.NotContains(t, env(), "API_KEY")
	assert.Empty(t, f.prompt.asked, "no session runs: nothing to ask")

	// Unchanged secrets: a warm start, again and again.
	for range 2 {
		f.rt.calls = nil
		_, err := f.m.Checkout("", []string{"true"})
		require.NoError(t, err, f.out.String())
		assert.Empty(t, f.rt.callsWith("delete"))
		assert.Contains(t, env(), "AGENT_TOKEN=placeholder")
	}

	// A more specific level of the same secret changes no variable.
	f.set("agent-token", secret.Repository, "", "repo-tok")
	f.rt.calls = nil
	_, err := f.m.Checkout("", []string{"true"})
	require.NoError(t, err, f.out.String())
	assert.Empty(t, f.rt.callsWith("delete"))

	f.out.Reset()
	require.NoError(t, f.m.UnsetSecret("agent-token", nil, ""))
	assert.Equal(t, 1, strings.Count(f.out.String(),
		"Environment variables a setup sets for agent-token take effect with crannog apply\n"), "once per name")
	assert.Empty(t, f.rt.callsWith("delete"), "unset rebuilds nothing")
	f.rt.calls = nil
	_, err = f.m.Checkout("", []string{"true"})
	require.NoError(t, err, f.out.String())
	assert.Len(t, f.rt.callsWith("delete "+tg.names.Container), 1, "a checkout without running sessions rebuilds")
	assert.NotContains(t, env(), "AGENT_TOKEN")
}

// The variables of a secret set for another crannog do not apply.
func TestSecretEnvOfAnotherCrannog(t *testing.T) {
	f := newFixture(t)
	s := secretEnvSetup(t, tokenSecretEnv)
	writeSetup(t, f.dir, s)
	main := f.existing("main", s)
	feature := f.existing("feature/x", s)
	f.set("api-key", secret.Crannog, "feature/x", "key")
	f.out.Reset()
	require.NoError(t, f.m.Apply(""))
	assert.Contains(t, f.out.String(), "is up to date")
	assert.NotContains(t, strings.Join(f.rt.specs[main.names.Container].Env, "\n"), "API_KEY")

	testgit.Git(t, f.dir, "add", ".crannog")
	testgit.Git(t, f.dir, "commit", "-m", "setup")
	testgit.Git(t, f.dir, "branch", "feature/x")
	require.NoError(t, f.m.Apply("feature/x"), f.out.String())
	assert.Contains(t, f.rt.specs[feature.names.Container].Env, "API_KEY=sk-proxy")
}

// Only a setup with secret_env reads crannog's keychain to expand
// config.yml; one that cannot be opened is then an error.
func TestSecretEnvReadsTheKeychainOnlyWhenUsed(t *testing.T) {
	f := newFixture(t)
	without := secretEnvSetup(t, "")
	f.set("a", secret.Global, "", "v")
	f.existing("main", without)
	writeSetup(t, f.dir, without)
	f.kc.noLogin = true

	require.NoError(t, f.m.Apply(""), f.out.String())
	assert.Contains(t, f.out.String(), "is up to date")

	// Reported before the approval the changed setup needs.
	writeSetup(t, f.dir, secretEnvSetup(t, tokenSecretEnv))
	assert.ErrorIs(t, f.m.Apply(""), keychain.ErrNoLoginItem)
	assert.Empty(t, f.prompt.asked)
}
