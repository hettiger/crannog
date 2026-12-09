# 0030. Seatbelt

- **Status:** Accepted
- **Date:** 2026-11-14

## Context

crannog writes and deletes files on the host. [ADR 0013](0013-host-file-access.md)
confines that to anchors in code, with `os.Root` and a unit test. Relying
on it means reviewing every change to file access, and it does not cover
the programs crannog runs (`git`, `container`). The reviewer should be able
to rely on one small, fixed list of places crannog can write to.

## Decision

- `crannog`, `git-remote-crannog` and `crannog-macos` confine themselves with Seatbelt, the
  macOS sandbox, before anything else runs: `main` replaces the process
  with `/usr/bin/sandbox-exec`, which runs the same binary with the same
  arguments. The kernel enforces the profile for the process and
  everything it runs, and it cannot be left.
- The binaries share one profile and the code that enters it, package
  `seatbelt`. The profile allows everything except writing files. Writes
  are allowed only in:
  - the anchors `~/.crannog` and the user's temporary directory
  - the current worktree, as a whole: crannog writes `.crannog` there,
    and git updates its files when `crannog merge` fast-forwards the
    checked-out branch
  - the common git directory of the current repository
  - the builder directory of Apple Containers,
    `~/Library/Application Support/com.apple.container/builder`
  - `/dev/null`, `/dev/dtracehelper` and the terminal devices
- The locations are fixed before entering and passed as parameters, with
  symlinks resolved, as Seatbelt compares resolved paths. Package `hostfs`
  resolves them. A current worktree or common git directory that is or
  contains the home directory is an error: all of the home directory
  would be writable.
- Every confined process runs a self-test first: creating
  `~/.crannog-sandbox-check` must fail with "operation not permitted". If
  the file can be created, it is deleted and the program fails. An
  environment variable marks a process started through `sandbox-exec`; it
  only saves entering again and is never trusted on its own.
- There is no way to turn Seatbelt off. On other systems than macOS the
  binaries fail.
- On macOS, `make test` runs the tests in Seatbelt with a profile of
  their own: only the user's temporary directory and the Go build cache
  are writable. Every test binary runs the self-test once when it
  starts, in an `init` of package `selftest`, so tests started without
  Seatbelt fail before any of them runs. Every package with tests
  imports `selftest` blank in a file `selftest_test.go`, also when it
  links it anyway; a test checks that. On other systems the tests run
  unconfined.
- The end-to-end smoke test and the spikes are not confined.

## Alternatives

- **Allowing only `crannog-*` in the temporary directory:** `container
  build` writes an archive of the build context directly into the user's
  temporary directory and ignores `$TMPDIR`. A rule for the archive's name
  would depend on an internal of the runtime.
- **Denying reads too:** much more to allow and to maintain; the goal is
  that crannog cannot damage files.
- **Only `.crannog` and its temporary siblings in the worktree:** that is
  all crannog's own code writes there, but `crannog merge` has git update
  the files of the checked-out branch. Seatbelt is to keep a bug from
  damaging the Mac, e.g. removing the home directory; the worktree's
  work is in git, and the user runs the same git commands without any
  sandbox.
- **The worktree writable only for `merge` and `push`:** keeps it out of
  reach of the other commands, but the command must be known before
  Seatbelt is entered, and it protects only uncommitted changes against
  crannog's own git operations, which are reviewable in one file
  ([ADR 0031](0031-process-starts.md)).
- **A static rule for every directory named `.crannog`:** needs no
  locations before entering, but allows writing in every repository.
- **Running `git-remote-crannog` in a profile of its own:** two profiles
  to review. Seatbelt also refuses to enter a second, different profile,
  and `crannog` runs the helper through `git push`.
- **Trusting the environment variable alone:** anyone can set it. The
  self-test fails then.
- **A switch to turn Seatbelt off:** then nobody can rely on it.
- **Letting the tests write to the Go module cache:** tests could then
  change the source of the dependencies the binaries are built from. The
  modules are downloaded before the tests run instead.
- **Only a Makefile target for the tests:** a plain `go test` on the Mac
  would still run unconfined.
- **Running the self-test in everything that gives tests access to
  files:** safe only as long as no such place is forgotten, and it does
  not stop a test that runs a program without accessing files.
- **Importing `selftest` only where it is not linked anyway**, e.g. in
  `testfs`: fewer files, but whether a package is covered then depends
  on its imports instead of being visible in the package.
- **Confining the smoke test and the spikes:** a script cannot be confined
  as a whole when it runs `crannog`, and what would remain is its own
  `rm -rf` of a directory it checks itself.

## Consequences

- A bug in crannog's file access, or in `git` and `container` as crannog
  runs them, cannot write outside of the list above.
- The runtime's daemon is not confined: what a guest can write to on the
  host follows from the mounts crannog passes, which stay a matter of
  review ([ADR 0014](0014-host-stays-out-of-guest-writable-directories.md)).
- Seatbelt does not confine what crannog asks git and `container` to do,
  e.g. which remote git removes, which branch it fast-forwards, where it
  pushes or which container is deleted. That is reviewable in one file
  per program ([ADR 0031](0031-process-starts.md)).
- `crannog push` runs the user's ssh and credential helpers in Seatbelt:
  they can read keys and credentials, but cannot store a new host key in
  `~/.ssh/known_hosts`, new credentials or an ssh control socket in
  `~/.ssh`, and a remote at a local path outside the writable places
  cannot be written.
- The temporary directory is writable as a whole. That crannog only
  creates `crannog-*` directories in it is enforced by `hostfs`, not by
  Seatbelt.
- The current worktree is writable as a whole, uncommitted files and
  nested repositories included. That crannog's own file access stays in
  `.crannog` is enforced by `hostfs`
  ([ADR 0013](0013-host-file-access.md)); what git changes there follows
  from the operations in `git.go`. The hooks of the user's repository
  can write there too.
- If a setup mounts a directory of the worktree into a crannog,
  `crannog merge` has git write where the guest can write
  ([ADR 0014](0014-host-stays-out-of-guest-writable-directories.md)).
- Seatbelt enters a second time only with the identical profile and
  parameters. `git-remote-crannog` therefore does not enter again when
  `crannog` runs it, and crannog cannot run inside the sandbox of another
  program: `sandbox-exec` fails with `sandbox_apply: Operation not
  permitted`.
- The self-test shows that the home directory is not writable, not that
  crannog's profile is the active one: with the variable set inside
  another program's sandbox, that sandbox's rules apply.
- Entering replaces the process, so unit tests cover the profile, the
  arguments and the self-test, but not Seatbelt itself. That is checked by
  the [spike](../spikes/seatbelt/README.md) and the smoke test.
- On a Mac, tests run from an editor or with a plain `go test` fail
  until they are started in Seatbelt.
- A new package with tests needs a `selftest_test.go`; the tests fail
  until it has one.
- A program that starts a given app through LaunchServices fails in
  Seatbelt, as in any sandbox: Zed's command line tool `zed` and
  `open -a <app> <url>`. Opening a URL with `open` works, so
  `crannog open` opens only URLs, e.g. `zed://` for Zed.
- Keychains outside the writable places are read-only, the login keychain too:
  what crannog needs written there, the password of its keychain of
  secrets, `install.sh` adds ([ADR 0033](0033-proxy-secrets.md)).
- `sandbox-exec` is deprecated by Apple but still what other tools use. An
  update of macOS or of Apple Containers can make crannog fail until the
  profile is adjusted; rerun the spike then.
