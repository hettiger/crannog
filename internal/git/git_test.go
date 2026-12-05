package git

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/testfs"
	"github.com/hettiger/crannog/internal/testgit"
)

const (
	remote = "crannog-main-0123abcd"
	url    = "crannog::main-0123abcd"
)

func TestReading(t *testing.T) {
	dir := testgit.Init(t)

	top, err := TopLevel(dir)
	require.NoError(t, err)
	assert.Equal(t, dir, top)

	b, err := CurrentBranch(dir)
	require.NoError(t, err)
	assert.Equal(t, "main", b)
	testgit.Git(t, dir, "checkout", "-q", "--detach")
	b, err = CurrentBranch(dir)
	require.NoError(t, err)
	assert.Empty(t, b, "detached")

	ok, err := HasBranch(dir, "main")
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = HasBranch(dir, "main^")
	require.NoError(t, err)
	assert.False(t, ok, "not a revision expression")

	testgit.Git(t, dir, "branch", "feature/x")
	testgit.Git(t, dir, "tag", "feature/x")
	branches, err := Branches(dir)
	require.NoError(t, err)
	assert.Equal(t, []string{"feature/x", "main"}, branches, "a tag of the same name changes nothing")

	commit, err := BranchCommit(dir, "main")
	require.NoError(t, err)
	assert.Equal(t, testgit.Git(t, dir, "rev-parse", "--short", "main"), commit)

	_, ok, err = Config(dir, "user.name")
	require.NoError(t, err)
	assert.False(t, ok)
	testgit.Git(t, dir, "config", "user.name", "Ada")
	v, ok, err := Config(dir, "user.name")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "Ada", v)
}

func TestRemotes(t *testing.T) {
	dir := testgit.Init(t)
	urls, err := RemoteURLs(dir)
	require.NoError(t, err)
	assert.Empty(t, urls)
	current, err := RemoteURL(dir, remote)
	require.NoError(t, err)
	assert.Empty(t, current)

	require.NoError(t, AddRemote(dir, remote, url))
	testgit.Git(t, dir, "remote", "add", "crannog-mine", "https://example.com/x")
	testgit.Git(t, dir, "remote", "add", "origin", "https://example.com/origin")
	assert.Equal(t, "never", testgit.Git(t, dir, "config", "remote."+remote+".followRemoteHEAD"))
	urls, err = RemoteURLs(dir)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{remote: url, "crannog-mine": "https://example.com/x"}, urls)

	require.NoError(t, RemoveRemote(dir, remote, url))
	require.NoError(t, RemoveRemote(dir, remote, url), "no remote, nothing to do")
	assert.Equal(t, "crannog-mine\norigin", testgit.Git(t, dir, "remote"))
}

// A remote with the crannog's name but another URL is the user's.
func TestRemoveRemoteLeavesTheUsersRemote(t *testing.T) {
	dir := testgit.Init(t)
	testgit.Git(t, dir, "remote", "add", remote, "https://example.com/x")
	require.NoError(t, RemoveRemote(dir, remote, url))
	assert.Equal(t, remote, testgit.Git(t, dir, "remote"))
}

// The writing functions accept only a crannog's remote and URL (ADR 0031).
func TestWritingRefusesWhatIsNotACrannogs(t *testing.T) {
	dir := testgit.Init(t)
	testgit.Git(t, dir, "remote", "add", "origin", "https://example.com/origin")
	config := testgit.Git(t, dir, "config", "--local", "--list")

	for _, tc := range []struct{ name, url string }{
		{"origin", url},
		{"crannog-", url},
		{"crannog-mine", url},
		{"--mirror", url},
		{remote, "https://example.com/x"},
		{remote, "origin"},
		{remote, "crannog::../x"},
		{remote, "crannog::other-0123abcd"},
	} {
		assert.Error(t, AddRemote(dir, tc.name, tc.url), "add %s %s", tc.name, tc.url)
		assert.Error(t, RemoveRemote(dir, tc.name, tc.url), "remove %s %s", tc.name, tc.url)
	}
	_, err := RemoteURL(dir, "origin")
	assert.Error(t, err)

	var out bytes.Buffer
	for _, u := range []string{"origin", "https://example.com/x", dir, "--all", "crannog::"} {
		assert.Error(t, PushToCrannog(dir, u, "main", &out), "push to %s", u)
		assert.Error(t, RefreshCrannog(dir, u, &out), "refresh %s", u)
	}
	assert.Error(t, PushToCrannog(dir, url, "", &out))
	for _, tc := range []struct{ name, url string }{{"origin", url}, {remote, "origin"}, {remote, "crannog::other-0123abcd"}} {
		assert.Error(t, FetchFromCrannog(dir, tc.name, tc.url, &out), "fetch %s %s", tc.name, tc.url)
	}
	for _, r := range []string{"origin", "--all", "crannog-mine"} {
		assert.Error(t, FastForward(dir, r, "main", &out), "fast-forward from %s", r)
	}
	assert.Empty(t, out.String(), "git did not run")
	assert.Equal(t, config, testgit.Git(t, dir, "config", "--local", "--list"))
}

// A value that is an argument of its own is never an option.
func TestArgumentsAreNotOptions(t *testing.T) {
	dir := testgit.Init(t)
	_, err := Tree(dir, "--output=x", ".")
	assert.ErrorContains(t, err, "invalid revision")
	_, err = Blob(dir, "--batch")
	assert.ErrorContains(t, err, "invalid object id")
	_, err = Blob(dir, "")
	assert.ErrorContains(t, err, "invalid object id")
	_, _, err = Config(dir, "--unset-all")
	assert.ErrorContains(t, err, "invalid configuration key")
}

// A tag named like the branch does not change the branch's name.
func TestCurrentBranchWithTagOfTheSameName(t *testing.T) {
	dir := testgit.Init(t)
	testgit.Git(t, dir, "tag", "main")
	b, err := CurrentBranch(dir)
	require.NoError(t, err)
	assert.Equal(t, "main", b)
}

// crannogRepo returns a repository standing in for the crannog of url:
// git in dir reaches it through url, which it holds as a clone of dir.
func crannogRepo(t *testing.T, dir string) string {
	t.Helper()
	parent := t.TempDir()
	testgit.Git(t, parent, "clone", "-q", dir, "crannog")
	c := filepath.Join(parent, "crannog")
	testgit.Git(t, dir, "config", "url."+c+".insteadOf", url)
	return c
}

// commit commits a new file in dir and returns the commit.
func commit(t *testing.T, dir, name string) string {
	t.Helper()
	testgit.WriteFile(t, dir, name, name+"\n", 0o644)
	testgit.Git(t, dir, "add", name)
	testgit.Git(t, dir, "commit", "-q", "-m", name)
	return testgit.Git(t, dir, "rev-parse", "HEAD")
}

func TestFetchFromCrannog(t *testing.T) {
	dir := testgit.Init(t)
	c := crannogRepo(t, dir)
	head := commit(t, c, "agent")
	testgit.Git(t, c, "tag", "v1")
	testgit.Git(t, c, "branch", "other")
	// The remote's own mappings are not used.
	testgit.Git(t, dir, "remote", "add", remote, url)
	testgit.Git(t, dir, "config", "remote."+remote+".fetch", "+refs/heads/*:refs/remotes/origin/*")

	var out bytes.Buffer
	require.NoError(t, FetchFromCrannog(dir, remote, url, &out))
	assert.Equal(t, "refs/heads/main\nrefs/remotes/"+remote+"/main\nrefs/remotes/"+remote+"/other",
		testgit.Git(t, dir, "for-each-ref", "--format=%(refname)"), "no tags, nothing in origin")
	assert.Equal(t, head, testgit.Git(t, dir, "rev-parse", "refs/remotes/"+remote+"/main"))

	ok, err := HasRemoteBranch(dir, remote, "main")
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = HasRemoteBranch(dir, remote, "gone")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestFastForward(t *testing.T) {
	setup := func(t *testing.T) (dir, head string) {
		dir = testgit.Init(t)
		c := crannogRepo(t, dir)
		head = commit(t, c, "agent")
		require.NoError(t, FetchFromCrannog(dir, remote, url, &bytes.Buffer{}))
		return dir, head
	}

	t.Run("checked out", func(t *testing.T) {
		dir, head := setup(t)
		testgit.Git(t, dir, "tag", remote+"/main") // never what is merged
		require.NoError(t, FastForward(dir, remote, "main", &bytes.Buffer{}))
		assert.Equal(t, head, testgit.Git(t, dir, "rev-parse", "HEAD"))
		assert.True(t, testfs.Exists(t, testfs.Root(t, dir), "agent"))
		assert.Empty(t, testgit.Git(t, dir, "status", "--porcelain"))
	})

	t.Run("not checked out", func(t *testing.T) {
		dir, head := setup(t)
		testgit.Git(t, dir, "switch", "-q", "-c", "other")
		require.NoError(t, FastForward(dir, remote, "main", &bytes.Buffer{}))
		assert.Equal(t, head, testgit.Git(t, dir, "rev-parse", "refs/heads/main"))
		assert.Equal(t, "other", testgit.Git(t, dir, "branch", "--show-current"))
		assert.False(t, testfs.Exists(t, testfs.Root(t, dir), "agent"))
	})

	t.Run("checked out in another worktree", func(t *testing.T) {
		dir, _ := setup(t)
		before := testgit.Git(t, dir, "rev-parse", "refs/heads/main")
		testgit.Git(t, dir, "switch", "-q", "-c", "other")
		testgit.Git(t, dir, "worktree", "add", "-q", filepath.Join(t.TempDir(), "wt"), "main")
		assert.Error(t, FastForward(dir, remote, "main", &bytes.Buffer{}))
		assert.Equal(t, before, testgit.Git(t, dir, "rev-parse", "refs/heads/main"))
	})

	for _, checkedOut := range []bool{true, false} {
		t.Run(fmt.Sprintf("diverged, checked out %v", checkedOut), func(t *testing.T) {
			dir, _ := setup(t)
			local := commit(t, dir, "local")
			if !checkedOut {
				testgit.Git(t, dir, "switch", "-q", "-c", "other")
			}
			assert.Error(t, FastForward(dir, remote, "main", &bytes.Buffer{}))
			assert.Equal(t, local, testgit.Git(t, dir, "rev-parse", "refs/heads/main"))
		})

		// A branch that already contains the crannog's stays as it is.
		t.Run(fmt.Sprintf("ahead, checked out %v", checkedOut), func(t *testing.T) {
			dir, _ := setup(t)
			testgit.Git(t, dir, "merge", "-q", "--ff-only", "refs/remotes/"+remote+"/main")
			local := commit(t, dir, "local")
			if !checkedOut {
				testgit.Git(t, dir, "switch", "-q", "-c", "other")
			}
			require.NoError(t, FastForward(dir, remote, "main", &bytes.Buffer{}))
			assert.Equal(t, local, testgit.Git(t, dir, "rev-parse", "refs/heads/main"))
		})
	}

	// The user's merge configuration cannot turn the fast-forward into a
	// squash or stash local changes away.
	t.Run("merge configuration", func(t *testing.T) {
		dir, head := setup(t)
		testgit.Git(t, dir, "config", "branch.main.mergeOptions", "--squash")
		testgit.Git(t, dir, "config", "merge.autoStash", "true")
		require.NoError(t, FastForward(dir, remote, "main", &bytes.Buffer{}))
		assert.Equal(t, head, testgit.Git(t, dir, "rev-parse", "HEAD"))
	})

	t.Run("local change in the way", func(t *testing.T) {
		dir, _ := setup(t)
		testgit.Git(t, dir, "config", "merge.autoStash", "true")
		testgit.WriteFile(t, dir, "agent", "mine\n", 0o644)
		before := testgit.Git(t, dir, "rev-parse", "HEAD")
		assert.Error(t, FastForward(dir, remote, "main", &bytes.Buffer{}))
		assert.Equal(t, before, testgit.Git(t, dir, "rev-parse", "HEAD"))
		assert.Equal(t, "mine", testfs.ReadFile(t, testfs.Root(t, dir), "agent")[:4])
	})
}

// Branches the crannog no longer has go, so that a renamed branch cannot
// block the next fetch.
func TestFetchFromCrannogPrunes(t *testing.T) {
	dir := testgit.Init(t)
	c := crannogRepo(t, dir)
	testgit.Git(t, c, "branch", "fix")
	require.NoError(t, FetchFromCrannog(dir, remote, url, &bytes.Buffer{}))
	testgit.Git(t, c, "branch", "-q", "-D", "fix")
	testgit.Git(t, c, "branch", "fix/a")
	require.NoError(t, FetchFromCrannog(dir, remote, url, &bytes.Buffer{}))
	assert.Equal(t, "refs/remotes/"+remote+"/fix/a\nrefs/remotes/"+remote+"/main",
		testgit.Git(t, dir, "for-each-ref", "--format=%(refname)", "refs/remotes/"))
}

// transferredCrannog returns a repository standing in for the crannog of
// url after the initial transfer of dir, which reaches it through url.
func transferredCrannog(t *testing.T, dir string) string {
	t.Helper()
	parent := t.TempDir()
	testgit.Git(t, parent, "init", "-q", "-b", "main", "crannog")
	c := filepath.Join(parent, "crannog")
	testgit.Git(t, c, "config", "receive.denyCurrentBranch", "updateInstead")
	testgit.Git(t, dir, "config", "url."+c+".insteadOf", url)
	require.NoError(t, PushToCrannog(dir, url, "main", &bytes.Buffer{}))
	return c
}

// refs returns the refs of dir below prefix with their commits or tag
// objects, one "<ref> <object>" per line.
func refs(t *testing.T, dir, prefix string) string {
	t.Helper()
	return testgit.Git(t, dir, "for-each-ref", "--format=%(refname) %(objectname)", prefix)
}

func TestRefreshCrannog(t *testing.T) {
	dir := testgit.Init(t)
	testgit.Git(t, dir, "branch", "gone")
	testgit.Git(t, dir, "branch", "fix")
	testgit.Git(t, dir, "tag", "v1")
	testgit.Git(t, dir, "tag", "moved")
	c := transferredCrannog(t, dir)

	// The agent works on its start branch, adds tags and a branch.
	agent := commit(t, c, "agent")
	testgit.Git(t, c, "tag", "agent")
	testgit.Git(t, c, "tag", "agent-only")
	testgit.Git(t, c, "branch", "agent-branch")
	// The user goes on: main moves, a branch is deleted, a branch replaces
	// one of the same prefix, a tag moves, a tag is deleted, new tags come.
	host := commit(t, dir, "host")
	testgit.Git(t, dir, "branch", "-q", "-D", "gone")
	testgit.Git(t, dir, "branch", "-q", "-D", "fix")
	testgit.Git(t, dir, "branch", "fix/a")
	testgit.Git(t, dir, "branch", "new")
	testgit.Git(t, dir, "tag", "-f", "moved")
	testgit.Git(t, dir, "tag", "-d", "v1")
	testgit.Git(t, dir, "tag", "v2")
	testgit.Git(t, dir, "tag", "-a", "-m", "annotated", "v3")
	// The user's tag of the agent's name wins.
	testgit.Git(t, dir, "tag", "agent", "HEAD~1")

	var out bytes.Buffer
	require.NoError(t, RefreshCrannog(dir, url, &out), out.String())

	assert.Equal(t, agent, testgit.Git(t, c, "rev-parse", "refs/heads/main"), "the start branch stays the agent's")
	assert.Equal(t, "refs/heads/agent-branch\nrefs/heads/main", testgit.Git(t, c, "for-each-ref", "--format=%(refname)", "refs/heads/"))
	assert.Equal(t, refs(t, dir, "refs/heads/"), strings.ReplaceAll(refs(t, c, "refs/remotes/origin/"), "refs/remotes/origin/", "refs/heads/"),
		"origin/* mirrors the local branches")
	assert.Equal(t, host, testgit.Git(t, c, "rev-parse", "refs/remotes/origin/main"))
	assert.Equal(t, refs(t, dir, "refs/tags/"), refs(t, c, "refs/tags/agent")+"\n"+refs(t, c, "refs/tags/moved")+"\n"+
		refs(t, c, "refs/tags/v2")+"\n"+refs(t, c, "refs/tags/v3"), "the user's tags arrive, moved and overwritten ones included")
	assert.Equal(t, agent, testgit.Git(t, c, "rev-parse", "refs/tags/agent-only"), "the agent's other tags stay")
	assert.Equal(t, "refs/tags/agent\nrefs/tags/agent-only\nrefs/tags/moved\nrefs/tags/v1\nrefs/tags/v2\nrefs/tags/v3",
		testgit.Git(t, c, "for-each-ref", "--format=%(refname)", "refs/tags/"), "a deleted tag stays")

	// Nothing new: nothing changes.
	out.Reset()
	all := refs(t, c, "")
	require.NoError(t, RefreshCrannog(dir, url, &out), out.String())
	assert.Equal(t, all, refs(t, c, ""))
}

// Without tags, the refresh works as well.
func TestRefreshCrannogWithoutTags(t *testing.T) {
	dir := testgit.Init(t)
	c := transferredCrannog(t, dir)
	host := commit(t, dir, "host")
	require.NoError(t, RefreshCrannog(dir, url, &bytes.Buffer{}))
	assert.Equal(t, host, testgit.Git(t, c, "rev-parse", "refs/remotes/origin/main"))
	assert.Empty(t, testgit.Git(t, c, "for-each-ref", "refs/tags/"))
}

// The transfer and the refresh never push submodules, whatever the
// user's push.recurseSubmodules says: with check, git would refuse a
// submodule commit its remote lacks, with on-demand push it there.
func TestPushingToACrannogIgnoresSubmodules(t *testing.T) {
	sub := testgit.Init(t)
	dir := testgit.Init(t)
	testgit.Git(t, dir, "-c", "protocol.file.allow=always", "submodule", "add", "-q", sub, "sub")
	testgit.Git(t, dir, "commit", "-q", "-m", "Add sub")
	// A commit in the submodule that its remote does not have.
	commit(t, filepath.Join(dir, "sub"), "local")
	testgit.Git(t, dir, "add", "sub")
	testgit.Git(t, dir, "commit", "-q", "-m", "Move sub")
	testgit.Git(t, dir, "config", "push.recurseSubmodules", "check")

	c := transferredCrannog(t, dir)
	commit(t, dir, "host")
	require.NoError(t, RefreshCrannog(dir, url, &bytes.Buffer{}))
	assert.Equal(t, testgit.Git(t, dir, "rev-parse", "HEAD"), testgit.Git(t, c, "rev-parse", "refs/remotes/origin/main"))
}

// The transfer and the refresh never run the user's pre-push hook: it
// guards publishing, and a crannog is a local sandbox.
func TestPushingToACrannogSkipsThePrePushHook(t *testing.T) {
	dir := testgit.Init(t)
	testgit.Git(t, dir, "tag", "v1")
	hooks := t.TempDir()
	testgit.WriteFile(t, hooks, "pre-push", "#!/bin/sh\nexit 1\n", 0o755)
	testgit.Git(t, dir, "config", "core.hooksPath", hooks)

	c := transferredCrannog(t, dir)
	host := commit(t, dir, "host")
	testgit.Git(t, dir, "tag", "v2")
	require.NoError(t, RefreshCrannog(dir, url, &bytes.Buffer{}))
	assert.Equal(t, host, testgit.Git(t, c, "rev-parse", "refs/remotes/origin/main"))
	assert.Equal(t, host, testgit.Git(t, c, "rev-parse", "refs/tags/v2"))
}

// The transfer and the refresh never sign, whatever the user's
// push.gpgSign says: the crannog does not accept signed pushes, and git
// would refuse to push at all.
func TestPushingToACrannogIgnoresPushGpgSign(t *testing.T) {
	dir := testgit.Init(t)
	testgit.Git(t, dir, "config", "push.gpgSign", "true")

	c := transferredCrannog(t, dir)
	host := commit(t, dir, "host")
	testgit.Git(t, dir, "tag", "v1")
	require.NoError(t, RefreshCrannog(dir, url, &bytes.Buffer{}))
	assert.Equal(t, host, testgit.Git(t, c, "rev-parse", "refs/remotes/origin/main"))
	assert.Equal(t, host, testgit.Git(t, c, "rev-parse", "refs/tags/v1"))
}

func TestPushBranchToUpstream(t *testing.T) {
	dir := testgit.Init(t)
	parent := t.TempDir()
	testgit.Git(t, parent, "init", "--bare", "-q", "upstream.git")
	upstream := filepath.Join(parent, "upstream.git")
	testgit.Git(t, dir, "remote", "add", "up", upstream)

	_, err := PushRemote(dir, "main")
	assert.ErrorContains(t, err, "no upstream branch and no push remote")
	assert.Error(t, PushBranch(dir, "main", &bytes.Buffer{}))

	testgit.Git(t, dir, "config", "branch.main.remote", "up")
	testgit.Git(t, dir, "config", "branch.main.merge", "refs/heads/main")
	r, err := PushRemote(dir, "main")
	require.NoError(t, err)
	assert.Equal(t, "up", r)

	// Neither the current branch nor push settings decide what is pushed.
	testgit.Git(t, dir, "config", "push.default", "nothing")
	testgit.Git(t, dir, "config", "push.followTags", "true")
	testgit.Git(t, dir, "tag", "-a", "-m", "v1", "v1")
	testgit.Git(t, dir, "switch", "-q", "-c", "other")
	require.NoError(t, PushBranch(dir, "main", &bytes.Buffer{}))
	assert.Equal(t, testgit.Git(t, dir, "rev-parse", "refs/heads/main"),
		testgit.Git(t, upstream, "rev-parse", "refs/heads/main"))
	assert.Equal(t, "refs/heads/main", testgit.Git(t, upstream, "for-each-ref", "--format=%(refname)"))

	for _, tc := range []struct{ remote, merge string }{
		{".", "refs/heads/main"},
		{"--mirror", "refs/heads/main"},
		{upstream, "refs/heads/main"},
		{"missing", "refs/heads/main"},
		{"up", "refs/tags/v1"},
	} {
		testgit.Git(t, dir, "config", "branch.main.remote", tc.remote)
		testgit.Git(t, dir, "config", "branch.main.merge", tc.merge)
		_, err := PushRemote(dir, "main")
		assert.Error(t, err, "%s %s", tc.remote, tc.merge)
	}
}

// A branch started from up/main tracks main. git push refuses to push it
// there by default, and so does crannog: the agent's work of a feature
// branch would land on main.
func TestPushBranchRefusesAnUpstreamWithAnotherName(t *testing.T) {
	dir := testgit.Init(t)
	parent := t.TempDir()
	testgit.Git(t, parent, "init", "--bare", "-q", "upstream.git")
	upstream := filepath.Join(parent, "upstream.git")
	testgit.Git(t, dir, "remote", "add", "up", upstream)
	testgit.Git(t, dir, "update-ref", "refs/remotes/up/main", "refs/heads/main")
	testgit.Git(t, dir, "branch", "-q", "--track", "feature", "refs/remotes/up/main")
	require.Equal(t, "refs/heads/main", testgit.Git(t, dir, "config", "branch.feature.merge"))

	_, err := PushRemote(dir, "feature")
	assert.ErrorContains(t, err, "the upstream of feature on up is refs/heads/main, not a branch of the same name")
	assert.Error(t, PushBranch(dir, "feature", &bytes.Buffer{}))
	assert.Empty(t, testgit.Git(t, upstream, "for-each-ref"))

	// pushRemote set to the upstream's remote changes nothing.
	testgit.Git(t, dir, "config", "branch.feature.pushRemote", "up")
	_, err = PushRemote(dir, "feature")
	assert.Error(t, err)
}

// A push remote wins over the upstream, as with git push: in a fork, the
// branch goes to the fork under its own name.
func TestPushBranchToPushRemote(t *testing.T) {
	dir := testgit.Init(t)
	parent := t.TempDir()
	repos := map[string]string{}
	for _, name := range []string{"upstream", "fork", "other"} {
		testgit.Git(t, parent, "init", "--bare", "-q", name+".git")
		repos[name] = filepath.Join(parent, name+".git")
		testgit.Git(t, dir, "remote", "add", name, repos[name])
	}
	pushRemote := func() string {
		t.Helper()
		r, err := PushRemote(dir, "main")
		require.NoError(t, err)
		return r
	}

	// Without an upstream, a push remote is enough.
	testgit.Git(t, dir, "config", "remote.pushDefault", "fork")
	assert.Equal(t, "fork", pushRemote())

	// An upstream with another name on another remote is no obstacle.
	testgit.Git(t, dir, "config", "branch.main.remote", "upstream")
	testgit.Git(t, dir, "config", "branch.main.merge", "refs/heads/trunk")
	assert.Equal(t, "fork", pushRemote())
	testgit.Git(t, dir, "config", "branch.main.pushRemote", "other")
	assert.Equal(t, "other", pushRemote(), "the branch's push remote wins")

	testgit.Git(t, dir, "config", "branch.main.pushRemote", "fork")
	require.NoError(t, PushBranch(dir, "main", &bytes.Buffer{}))
	assert.Equal(t, "refs/heads/main", testgit.Git(t, repos["fork"], "for-each-ref", "--format=%(refname)"))
	assert.Empty(t, testgit.Git(t, repos["upstream"], "for-each-ref"))

	for _, r := range []string{"missing", ".", "--all", "upstream"} {
		testgit.Git(t, dir, "config", "branch.main.pushRemote", r)
		_, err := PushRemote(dir, "main")
		assert.Error(t, err, r)
	}
}

// The branch names that end up in refs and refspecs.
func TestBranchNames(t *testing.T) {
	dir := testgit.Init(t)
	var out bytes.Buffer
	for _, b := range []string{"", "-x", "+main", "main:refs/heads/x", "*", "a b", "main^"} {
		assert.Error(t, FastForward(dir, remote, b, &out), "%q", b)
		assert.Error(t, PushBranch(dir, b, &out), "%q", b)
		_, err := HasRemoteBranch(dir, remote, b)
		assert.Error(t, err, "%q", b)
	}
	assert.Empty(t, out.String(), "git did not run")
}

func TestDiffDirs(t *testing.T) {
	dir := testgit.Init(t)
	testgit.WriteFile(t, dir, "a/f", "one\n", 0o644)
	testgit.WriteFile(t, dir, "b/f", "two\n", 0o644)
	var out bytes.Buffer
	require.NoError(t, DiffDirs(dir, "a", "b", &out, false))
	assert.Contains(t, out.String(), "-one\n+two\n")

	out.Reset()
	require.NoError(t, DiffDirs(dir, "a", "a", &out, false))
	assert.Empty(t, out.String())
}
