// Package git runs the user's git on the host. It is the only place that
// starts git and has one function per operation crannog needs: no function
// takes free arguments for git (ADR 0031).
package git

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/hettiger/crannog/internal/naming"
	"github.com/hettiger/crannog/internal/slug"
)

// helper is the remote helper git runs for crannog:: URLs (ADR 0015).
const helper = "git-remote-crannog"

// command returns a git command that runs in dir.
func command(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	return cmd
}

// run runs git in dir and returns its stdout without the trailing newline.
// On failure, the error contains git's stderr.
func run(dir string, args ...string) (string, error) {
	out, err := output(dir, args...)
	return strings.TrimRight(string(out), "\n"), err
}

// output runs git in dir and returns its stdout unchanged.
func output(dir string, args ...string) ([]byte, error) {
	cmd := command(dir, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, &Error{Args: args, Stderr: strings.TrimSpace(stderr.String()), Err: err}
	}
	return out, nil
}

// Error is a failed git command.
type Error struct {
	Args   []string
	Stderr string
	Err    error
}

func (e *Error) Error() string {
	msg := fmt.Sprintf("git %s: %v", strings.Join(e.Args, " "), e.Err)
	if e.Stderr != "" {
		msg += ": " + e.Stderr
	}
	return msg
}

func (e *Error) Unwrap() error { return e.Err }

// exitCode returns the exit code of a failed git command, or -1.
func exitCode(err error) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}

// argument refuses a value that git would read as an option where it
// becomes an argument of its own.
func argument(what, v string) error {
	if v == "" || strings.HasPrefix(v, "-") {
		return fmt.Errorf("git: invalid %s %q", what, v)
	}
	return nil
}

// branchName refuses a branch name that would change the meaning of a ref
// or refspec it is put in: an option, a :, a + or a pattern. git refuses
// the other characters a branch name cannot have.
func branchName(b string) error {
	if err := argument("branch", b); err != nil {
		return err
	}
	if strings.HasPrefix(b, "+") || strings.ContainsAny(b, ":*?[\\^~ ") {
		return fmt.Errorf("git: invalid branch %q", b)
	}
	return nil
}

// crannogRemote refuses every remote name but crannog-<slug> and returns
// the slug: other remotes are the user's (ADR 0015).
func crannogRemote(name string) (string, error) {
	s, ok := strings.CutPrefix(name, naming.RemotePrefix)
	if !ok || !slug.Valid(s) {
		return "", fmt.Errorf("git: %q is not the remote of a crannog", name)
	}
	return s, nil
}

// crannogURL refuses every URL but crannog::<slug> and returns the slug.
func crannogURL(url string) (string, error) {
	s, ok := naming.SlugFromURL(url)
	if !ok {
		return "", fmt.Errorf("git: %q is not the URL of a crannog", url)
	}
	return s, nil
}

// crannogRemoteWithURL refuses a remote and a URL that do not belong to
// the same crannog.
func crannogRemoteWithURL(name, url string) error {
	s, err := crannogRemote(name)
	if err != nil {
		return err
	}
	u, err := crannogURL(url)
	if err != nil {
		return err
	}
	if s != u {
		return fmt.Errorf("git: the remote %s and the URL %s belong to different crannogs", name, url)
	}
	return nil
}

// CheckHelper fails if git cannot find the remote helper.
func CheckHelper() error {
	if _, err := exec.LookPath(helper); err != nil {
		return errors.New(helper + " is not in PATH; install it next to crannog")
	}
	return nil
}

// Reading.

// TopLevel returns the top level of the worktree that contains dir.
func TopLevel(dir string) (string, error) {
	return run(dir, "rev-parse", "--show-toplevel")
}

// CommonDir returns the absolute path of the git common dir of the
// repository at dir.
func CommonDir(dir string) (string, error) {
	return run(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
}

// Worktrees returns the output of git worktree list --porcelain.
func Worktrees(dir string) (string, error) {
	return run(dir, "worktree", "list", "--porcelain")
}

// CurrentBranch returns the branch checked out in the worktree at dir, or
// "" on a detached HEAD. It reads the full ref: --short would shorten it
// to heads/<branch> if a tag has the branch's name.
func CurrentBranch(dir string) (string, error) {
	ref, err := run(dir, "symbolic-ref", "--quiet", "HEAD")
	if exitCode(err) == 1 {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	b, ok := strings.CutPrefix(ref, "refs/heads/")
	if !ok {
		return "", nil
	}
	return b, nil
}

// HasBranch reports whether branch is a local branch. show-ref takes the
// name literally; rev-parse would also accept revision expressions such
// as main^ or main@{1}.
func HasBranch(dir, branch string) (bool, error) {
	_, err := run(dir, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
	if exitCode(err) == 1 {
		return false, nil
	}
	return err == nil, err
}

// Branches returns the names of the local branches, sorted. A tag or
// remote-tracking branch of the same name does not change a name, as it
// would with %(refname:short).
func Branches(dir string) ([]string, error) {
	out, err := run(dir, "for-each-ref", "--format=%(refname)", "refs/heads/")
	if err != nil || out == "" {
		return nil, err
	}
	var branches []string
	for _, ref := range strings.Split(out, "\n") {
		branches = append(branches, strings.TrimPrefix(ref, "refs/heads/"))
	}
	return branches, nil
}

// BranchCommit returns the abbreviated hash of the commit of a local
// branch.
func BranchCommit(dir, branch string) (string, error) {
	return run(dir, "rev-parse", "--short", "refs/heads/"+branch)
}

// HasRemoteBranch reports whether a crannog's remote-tracking branch for
// branch exists.
func HasRemoteBranch(dir, remote, branch string) (bool, error) {
	if _, err := crannogRemote(remote); err != nil {
		return false, err
	}
	if err := branchName(branch); err != nil {
		return false, err
	}
	_, err := run(dir, "show-ref", "--verify", "--quiet", "refs/remotes/"+remote+"/"+branch)
	if exitCode(err) == 1 {
		return false, nil
	}
	return err == nil, err
}

// PushRemote returns the remote a local branch is pushed to, as git push
// decides it without settings of crannog's own: branch.<branch>.pushRemote,
// else remote.pushDefault, else the upstream's branch.<branch>.remote. The
// branch is pushed under its own name. Like git push by default
// (push.default=simple), it refuses a branch whose upstream on that remote
// has another name: a feature branch started from origin/main would
// otherwise land on main. Without a push remote and an upstream, or with a
// remote that is not configured, it fails.
func PushRemote(dir, branch string) (string, error) {
	if err := branchName(branch); err != nil {
		return "", err
	}
	upstream, hasUpstream, err := Config(dir, "branch."+branch+".remote")
	if err != nil {
		return "", err
	}
	merge, hasMerge, err := Config(dir, "branch."+branch+".merge")
	if err != nil {
		return "", err
	}
	hasUpstream = hasUpstream && hasMerge
	remote, ok, err := Config(dir, "branch."+branch+".pushRemote")
	if err == nil && !ok {
		remote, ok, err = Config(dir, "remote.pushDefault")
	}
	if err != nil {
		return "", err
	}
	if !ok {
		remote, ok = upstream, hasUpstream
	}
	if !ok {
		return "", fmt.Errorf("%s has no upstream branch and no push remote; set one with: git branch --set-upstream-to=<remote>/<branch> %s", branch, branch)
	}
	if err := argument("remote", remote); err != nil {
		return "", err
	}
	if _, ok, err := Config(dir, "remote."+remote+".url"); err != nil || !ok {
		if err == nil {
			err = fmt.Errorf("%s is pushed to %s, which is not a configured remote", branch, remote)
		}
		return "", err
	}
	if hasUpstream && remote == upstream && merge != "refs/heads/"+branch {
		return "", fmt.Errorf("the upstream of %s on %s is %s, not a branch of the same name; crannog pushes only under the same name, like git push", branch, remote, merge)
	}
	return remote, nil
}

// Config returns the value of a configuration key and whether it is set.
func Config(dir, key string) (string, bool, error) {
	if err := argument("configuration key", key); err != nil {
		return "", false, err
	}
	v, err := run(dir, "config", "--get", key)
	if exitCode(err) == 1 {
		return "", false, nil
	}
	return v, err == nil, err
}

// RemoteURL returns the URL of a remote named like a crannog's, or "" if
// there is none.
func RemoteURL(dir, name string) (string, error) {
	if _, err := crannogRemote(name); err != nil {
		return "", err
	}
	url, _, err := Config(dir, "remote."+name+".url")
	return url, err
}

// RemoteURLs returns the URLs of all remotes whose names start like a
// crannog's, by name. They can be the user's.
func RemoteURLs(dir string) (map[string]string, error) {
	out, err := run(dir, "config", "--get-regexp", `^remote\.`+naming.RemotePrefix+`.*\.url$`)
	if exitCode(err) == 1 {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	urls := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		key, url, ok := strings.Cut(l, " ")
		if !ok {
			continue
		}
		urls[strings.TrimSuffix(strings.TrimPrefix(key, "remote."), ".url")] = url
	}
	return urls, nil
}

// Files returns the files below a path that are tracked, or untracked and
// not ignored, in the worktree at dir, each followed by a NUL.
func Files(dir, pathspec string) ([]byte, error) {
	return output(dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", pathspec)
}

// Tree returns the entries below a path in a revision as git ls-tree -r
// prints them, each followed by a NUL.
func Tree(dir, rev, pathspec string) ([]byte, error) {
	if err := argument("revision", rev); err != nil {
		return nil, err
	}
	return output(dir, "ls-tree", "-r", "-z", "--full-tree", rev, "--", pathspec)
}

// Blob returns the content of the blob with the given object id.
func Blob(dir, object string) ([]byte, error) {
	if object == "" || strings.Trim(object, "0123456789abcdef") != "" {
		return nil, fmt.Errorf("git: invalid object id %q", object)
	}
	return output(dir, "cat-file", "blob", object)
}

// Status returns the uncommitted changes below a path in the worktree at
// dir, untracked files included, as git status --porcelain prints them.
func Status(dir, pathspec string) (string, error) {
	return run(dir, "status", "--porcelain", "--untracked-files=all", "--", pathspec)
}

// DiffDirs writes the difference between the directories a and b in dir
// to out. It compares files only and needs no repository. With pager, git
// may show the difference in the user's pager.
func DiffDirs(dir, a, b string, out io.Writer, pager bool) error {
	args := []string{"-c", "core.quotepath=false"}
	if !pager {
		args = append(args, "--no-pager")
	}
	args = append(args, "diff", "--no-index", "--no-prefix", "--", a, b)
	cmd := command(dir, args...)
	cmd.Stdout = out
	cmd.Stderr = out
	// git diff exits with 1 if there are differences.
	if err := cmd.Run(); err != nil && exitCode(err) != 1 {
		return fmt.Errorf("git diff: %w", err)
	}
	return nil
}

// Writing. These functions change the user's repository or send it
// somewhere. They accept only a crannog's remote and URL, with two
// exceptions the user asks for by command (ADR 0031): fast-forwarding a
// local branch to a crannog's branch, and pushing a branch where git push
// would push it.

// AddRemote adds the remote of a crannog and keeps git from following the
// crannog's HEAD.
func AddRemote(dir, name, url string) error {
	if err := crannogRemoteWithURL(name, url); err != nil {
		return err
	}
	if _, err := run(dir, "remote", "add", name, url); err != nil {
		return err
	}
	_, err := run(dir, "config", "remote."+name+".followRemoteHEAD", "never")
	return err
}

// RemoveRemote removes the remote of a crannog with its remote-tracking
// branches. A remote of that name with another URL is the user's and
// stays; one with other fetch mappings than git remote add writes is an
// error, as removing it would delete the refs they name.
func RemoveRemote(dir, name, url string) error {
	if err := crannogRemoteWithURL(name, url); err != nil {
		return err
	}
	current, err := RemoteURL(dir, name)
	if err != nil || current != url {
		return err
	}
	mappings, err := run(dir, "config", "--get-all", "remote."+name+".fetch")
	if err != nil && exitCode(err) != 1 {
		return err
	}
	if err != nil || mappings != "+refs/heads/*:refs/remotes/"+name+"/*" {
		return fmt.Errorf("refusing to remove remote %s: unexpected fetch mappings", name)
	}
	_, err = run(dir, "remote", "remove", name)
	return err
}

// PushToCrannog pushes the repository to a new crannog: all branches as
// origin/*, all tags, and the start branch as a local branch, like in a
// fresh clone (ADR 0015). It pushes to the URL, not to a configured
// remote, never with force and never submodules, which the user's
// push.recurseSubmodules could push to their own remotes. The user's
// pre-push hook does not run: it guards publishing, and a crannog is a
// local sandbox. git's output goes to out.
func PushToCrannog(dir, url, branch string, out io.Writer) error {
	if _, err := crannogURL(url); err != nil {
		return err
	}
	if branch == "" {
		return errors.New("git: no branch to push")
	}
	cmd := command(dir, "push", "--quiet", "--no-verify", "--recurse-submodules=no", url,
		"refs/heads/*:refs/remotes/origin/*",
		"refs/tags/*:refs/tags/*",
		"refs/heads/"+branch+":refs/heads/"+branch)
	cmd.Stdout = out
	cmd.Stderr = out
	return cmd.Run()
}

// RefreshCrannog brings the state of the repository into a running
// crannog, as a git fetch origin there would (ADR 0015): every branch as
// origin/*, with force, removing the origin/* of branches the repository
// no longer has, and the tags the crannog does not have yet. Tags the
// crannog has are never changed or removed, and its local branches stay as
// they are. It pushes to the URL, not to a configured remote, neither
// follows tags nor pushes submodules, and does not run the user's pre-push
// hook, like PushToCrannog. git's output goes to out.
func RefreshCrannog(dir, url string, out io.Writer) error {
	if _, err := crannogURL(url); err != nil {
		return err
	}
	// The tags of the crannog are read first: a tag the push below cannot
	// change is never in it, so it cannot fail on one.
	missing, err := missingTags(dir, url)
	if err != nil {
		return err
	}
	if err := runTo(out, dir, "push", "--quiet", "--no-verify", "--prune", "--no-follow-tags", "--recurse-submodules=no",
		url, "+refs/heads/*:refs/remotes/origin/*"); err != nil {
		return err
	}
	if len(missing) == 0 {
		return nil
	}
	args := []string{"push", "--quiet", "--no-verify", "--no-follow-tags", "--recurse-submodules=no", url}
	for _, ref := range missing {
		args = append(args, ref+":"+ref)
	}
	return runTo(out, dir, args...)
}

// missingTags returns the full refs of the repository's tags that the
// crannog at url does not have, whatever its tags of other names point to.
func missingTags(dir, url string) ([]string, error) {
	local, err := run(dir, "for-each-ref", "--format=%(refname)", "refs/tags/")
	if err != nil || local == "" {
		return nil, err
	}
	remote, err := run(dir, "ls-remote", "--tags", "--refs", url)
	if err != nil {
		return nil, err
	}
	has := map[string]bool{}
	for _, l := range strings.Split(remote, "\n") {
		if _, ref, ok := strings.Cut(l, "\t"); ok {
			has[ref] = true
		}
	}
	var missing []string
	for _, ref := range strings.Split(local, "\n") {
		if !has[ref] {
			missing = append(missing, ref)
		}
	}
	return missing, nil
}

// FetchFromCrannog fetches the branches of a running crannog into its
// remote-tracking branches, refs/remotes/<remote>/*, and prunes those the
// crannog no longer has. It fetches from the URL, not the configured
// remote, so that settings of the remote cannot add other destinations,
// and neither tags nor submodules. git's output goes to out.
func FetchFromCrannog(dir, remote, url string, out io.Writer) error {
	if err := crannogRemoteWithURL(remote, url); err != nil {
		return err
	}
	return runTo(out, dir, "fetch", "--no-tags", "--no-recurse-submodules", "--prune",
		url, "+refs/heads/*:refs/remotes/"+remote+"/*")
}

// FastForward fast-forwards the local branch to the crannog's
// remote-tracking branch of the same name, never anything else; a branch
// that already contains it stays. If the branch is checked out in the
// worktree at dir, git merge --ff-only also updates the worktree;
// otherwise only the branch moves, and git refuses if it is checked out
// in another worktree. git's output goes to out.
func FastForward(dir, remote, branch string, out io.Writer) error {
	if _, err := crannogRemote(remote); err != nil {
		return err
	}
	if err := branchName(branch); err != nil {
		return err
	}
	source := "refs/remotes/" + remote + "/" + branch
	target := "refs/heads/" + branch
	_, err := run(dir, "merge-base", "--is-ancestor", source, target)
	if err == nil {
		return nil
	}
	if exitCode(err) != 1 {
		return err
	}
	current, err := CurrentBranch(dir)
	if err != nil {
		return err
	}
	if current == branch {
		// git merge always merges into HEAD. The options keep the user's
		// configuration (branch.<branch>.mergeOptions, merge.autoStash)
		// from turning it into something else.
		err = runTo(out, dir, "merge", "--ff-only", "--no-squash", "--no-autostash", source)
	} else {
		// From this repository itself: without a + git updates the branch
		// only if it is a fast-forward and not checked out anywhere.
		err = runTo(out, dir, "fetch", "--no-tags", "--no-recurse-submodules", ".", source+":"+target)
	}
	if err != nil {
		return err
	}
	want, err := run(dir, "rev-parse", "--verify", "--end-of-options", source)
	if err != nil {
		return err
	}
	got, err := run(dir, "rev-parse", "--verify", "--end-of-options", target)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("git: %s is at %s, not at %s", target, got, want)
	}
	return nil
}

// PushBranch pushes a local branch under its own name to its push remote
// (see PushRemote), never with force, and nothing else: no tags, no
// submodules. git's output goes to out.
func PushBranch(dir, branch string, out io.Writer) error {
	remote, err := PushRemote(dir, branch)
	if err != nil {
		return err
	}
	ref := "refs/heads/" + branch
	return runTo(out, dir, "push", "--no-follow-tags", "--recurse-submodules=no",
		remote, ref+":"+ref)
}

// runTo runs git in dir with its output going to out.
func runTo(out io.Writer, dir string, args ...string) error {
	cmd := command(dir, args...)
	cmd.Stdout = out
	cmd.Stderr = out
	if err := cmd.Run(); err != nil {
		return &Error{Args: args, Err: err}
	}
	return nil
}
