package crannog

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/testgit"
)

// withSession prepares the crannog of branch as running with a session,
// its URL leading to a bare repository standing in for the repository in
// the crannog after the initial transfer. It returns the repository; the
// session ends with the test.
func (f *fixture) withSession(branch string) (*target, string) {
	f.t.Helper()
	tg := f.existing(branch, defaultSetup(f.t))
	f.running(tg)
	bare := f.redirectURL(tg)
	require.NoError(f.t, f.m.transferRepository(tg))
	sess, _, err := tg.dir.registerSession("true", false)
	require.NoError(f.t, err)
	f.t.Cleanup(func() { sess.Unlock() })
	return tg, bare
}

// hostChanges changes the repository after the initial transfer: a new
// commit on main, a new branch, a new tag, and the branch old deleted.
func (f *fixture) hostChanges() string {
	f.t.Helper()
	head := agentCommit(f.t, f.dir, "host")
	testgit.Git(f.t, f.dir, "branch", "new")
	testgit.Git(f.t, f.dir, "tag", "v1")
	testgit.Git(f.t, f.dir, "branch", "-q", "-D", "old")
	return head
}

// origin returns the origin/* refs and tags of a repository standing in
// for the crannog's.
func origin(t *testing.T, dir string) string {
	t.Helper()
	return testgit.Git(t, dir, "for-each-ref", "--format=%(refname)", "refs/remotes/origin/", "refs/tags/")
}

const refreshed = "refs/remotes/origin/main\nrefs/remotes/origin/new\nrefs/tags/v1"

func TestRefresh(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	testgit.Git(t, f.dir, "branch", "old")
	_, bare := f.withSession("main")
	start := testgit.Git(t, bare, "rev-parse", "refs/heads/main")
	head := f.hostChanges()

	require.NoError(t, f.m.Refresh(""), f.out.String())
	assert.Equal(t, refreshed, origin(t, bare), "while a session runs")
	assert.Equal(t, head, testgit.Git(t, bare, "rev-parse", "refs/remotes/origin/main"))
	assert.Equal(t, start, testgit.Git(t, bare, "rev-parse", "refs/heads/main"), "the start branch stays")
	assert.Contains(t, f.out.String(), "✓ Refreshed the crannog of main")
}

func TestRefreshAStoppedCrannog(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	f.existing("main", defaultSetup(t))

	require.NoError(t, f.m.Refresh(""))
	assert.Contains(t, f.out.String(), "The crannog of main is not running; the next crannog checkout refreshes it")
	assert.Empty(t, f.rt.callsWith("start"), "nothing is started")
}

// A running crannog without a session is stopped by the repair first.
func TestRefreshAnIdleCrannog(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	tg := f.existing("main", defaultSetup(t))
	f.running(tg)

	require.NoError(t, f.m.Refresh(""))
	assert.Contains(t, f.out.String(), "The crannog of main is not running")
}

func TestRefreshFails(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	tg := f.existing("main", defaultSetup(t))
	f.running(tg)
	sess, _, err := tg.dir.registerSession("true", false)
	require.NoError(t, err)
	defer sess.Unlock()

	// No redirect: the push fails through the stub helper.
	assert.Error(t, f.m.Refresh(""))
	assert.ErrorContains(t, f.m.Refresh("other"), "there is no crannog for other")
}

func TestRefreshAll(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	testgit.Git(t, f.dir, "branch", "old")
	testgit.Git(t, f.dir, "branch", "feature/a")
	testgit.Git(t, f.dir, "branch", "feature/b")
	f.existing("feature/b", defaultSetup(t))
	_, a := f.withSession("feature/a")
	_, m := f.withSession("main")
	f.hostChanges()

	require.NoError(t, f.m.RefreshAll(), f.out.String())
	for _, bare := range []string{a, m} {
		assert.Equal(t, "refs/remotes/origin/feature/a\nrefs/remotes/origin/feature/b\n"+refreshed, origin(t, bare))
	}
	assert.Contains(t, f.out.String(), "Refreshed the crannog of feature/a")
	assert.Contains(t, f.out.String(), "Refreshed the crannog of main")
	assert.NotContains(t, f.out.String(), "feature/b", "a stopped crannog is skipped")
}

// A failure does not keep the others from being refreshed.
func TestRefreshAllGoesOnAfterAFailure(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	testgit.Git(t, f.dir, "branch", "old")
	testgit.Git(t, f.dir, "branch", "feature/a")
	_, a := f.withSession("feature/a")
	_, m := f.withSession("main")
	// Without the redirect, the push fails through the stub helper.
	testgit.Git(t, f.dir, "config", "--unset", "url."+a+".insteadOf")
	f.hostChanges()

	err := f.m.RefreshAll()
	assert.ErrorContains(t, err, "refreshing failed for the crannog of feature/a")
	assert.Contains(t, f.out.String(), "Refreshing the crannog of feature/a failed")
	assert.Equal(t, "refs/remotes/origin/feature/a\n"+refreshed, origin(t, m))
}

func TestRefreshAllWithoutRunningCrannogs(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	f.existing("main", defaultSetup(t))

	require.NoError(t, f.m.RefreshAll())
	assert.Contains(t, f.out.String(), "No crannog of this repository is running")
}

func TestCheckoutRefreshesWithoutSessions(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	testgit.Git(t, f.dir, "branch", "old")
	tg := f.target("main")
	bare := f.redirectURL(tg)
	_, err := f.m.Checkout("", []string{"true"})
	require.NoError(t, err, f.out.String())
	assert.NotContains(t, f.out.String(), "Refreshing", "a new crannog has everything")
	start := testgit.Git(t, bare, "rev-parse", "refs/heads/main")
	head := f.hostChanges()

	// Next to a running session, nothing is refreshed.
	sess, _, err := tg.dir.registerSession("true", false)
	require.NoError(t, err)
	_, err = f.m.Checkout("", []string{"true"})
	require.NoError(t, err, f.out.String())
	sess.Unlock()
	assert.Equal(t, "refs/remotes/origin/main\nrefs/remotes/origin/old", origin(t, bare))

	_, err = f.m.Checkout("", []string{"true"})
	require.NoError(t, err, f.out.String())
	assert.Equal(t, refreshed, origin(t, bare))
	assert.Equal(t, head, testgit.Git(t, bare, "rev-parse", "refs/remotes/origin/main"))
	assert.Equal(t, start, testgit.Git(t, bare, "rev-parse", "refs/heads/main"), "the start branch stays")
}

// A failed refresh is a warning: the session starts.
func TestCheckoutStartsTheSessionWhenTheRefreshFails(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	tg := f.existing("main", defaultSetup(t))

	// No redirect: the push fails through the stub helper.
	code, err := f.m.Checkout("", []string{"true"})
	require.NoError(t, err, f.out.String())
	assert.Equal(t, 0, code)
	assert.Contains(t, f.out.String(), "Refreshing the crannog of main failed, the session starts with its previous state")
	n, err := tg.dir.sessions(false)
	require.NoError(t, err)
	assert.Equal(t, 0, n)
}

// A crannog destroyed while waiting for its lock is reported as such:
// crannog refresh -a skips it, crannog refresh says there is none.
func TestRefreshACrannogDestroyedMeanwhile(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	tg := f.existing("main", defaultSetup(t))
	f.running(tg)
	require.NoError(t, tg.dir.removeAll())

	_, err := f.m.refreshIfRunning(tg)
	assert.ErrorIs(t, err, errDestroyedMeanwhile)
	exists, err := tg.dir.exists()
	require.NoError(t, err)
	assert.False(t, exists, "the host directory is not created again")
}
