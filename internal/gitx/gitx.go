// Package gitx is a thin wrapper over the system git binary invoked with
// os/exec. The core never links a git library; every ref, worktree, and
// branch operation goes through the commands here so that git's own rules
// (notably check-ref-format) are authoritative.
package gitx

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// MinVersion is the lowest git version the tool supports. 2.5 introduced
// `git worktree add -b`.
var MinVersion = [2]int{2, 5}

// CommandError carries a failed git invocation's arguments and stderr.
type CommandError struct {
	Args   []string
	Stderr string
	Err    error
}

func (e *CommandError) Error() string {
	if e.Stderr != "" {
		return fmt.Sprintf("git %s: %s", strings.Join(e.Args, " "), e.Stderr)
	}
	return fmt.Sprintf("git %s: %v", strings.Join(e.Args, " "), e.Err)
}

func (e *CommandError) Unwrap() error { return e.Err }

// run executes `git <args...>` and returns trimmed stdout.
func run(args ...string) (string, error) { return runEnv(nil, args...) }

// runEnv is run with extra KEY=VALUE entries added to git's environment.
func runEnv(env []string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	if len(env) > 0 {
		cmd.Env = append(cmd.Environ(), env...)
	}
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return out.String(), &CommandError{Args: args, Stderr: strings.TrimSpace(errb.String()), Err: err}
	}
	return out.String(), nil
}

// isCleanNonZero reports whether err is a git command that ran but exited
// non-zero (as opposed to git failing to start).
func isCleanNonZero(err error) bool {
	_, ok := errors.AsType[*exec.ExitError](err)
	return ok
}

// exitOK reports whether `git <args...>` exited zero, distinguishing a clean
// non-zero exit (ok=false, err=nil) from an operational failure (err!=nil).
func exitOK(args ...string) (bool, error) {
	_, err := run(args...)
	if err == nil {
		return true, nil
	}
	if isCleanNonZero(err) {
		return false, nil
	}
	return false, err
}

// Preflight verifies git is on PATH and new enough. Call before any mutation.
func Preflight() error {
	if _, err := exec.LookPath("git"); err != nil {
		return fmt.Errorf("git not found on PATH: %w", err)
	}
	v, err := Version()
	if err != nil {
		return err
	}
	maj, min, err := parseVersion(v)
	if err != nil {
		return err
	}
	if maj < MinVersion[0] || (maj == MinVersion[0] && min < MinVersion[1]) {
		return fmt.Errorf("git %s is too old; need >= %d.%d", v, MinVersion[0], MinVersion[1])
	}
	return nil
}

// Version returns the running git's version string, e.g. "2.43.0".
func Version() (string, error) {
	out, err := run("--version")
	if err != nil {
		return "", err
	}
	fields := strings.Fields(strings.TrimSpace(out))
	if len(fields) < 3 || fields[0] != "git" || fields[1] != "version" {
		return "", fmt.Errorf("unexpected `git --version` output: %q", out)
	}
	return fields[2], nil
}

func parseVersion(v string) (major, minor int, err error) {
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		return 0, 0, fmt.Errorf("cannot parse git version %q", v)
	}
	major, err = strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, fmt.Errorf("cannot parse git version %q: %w", v, err)
	}
	// Minor may carry a suffix like "2" in "2.39.3.windows.1"; take leading digits.
	minorDigits := parts[1]
	for i, r := range minorDigits {
		if r < '0' || r > '9' {
			minorDigits = minorDigits[:i]
			break
		}
	}
	if minorDigits == "" {
		return major, 0, nil
	}
	minor, err = strconv.Atoi(minorDigits)
	if err != nil {
		return 0, 0, fmt.Errorf("cannot parse git version %q: %w", v, err)
	}
	return major, minor, nil
}

// CheckRefFormat runs `git check-ref-format <ref>`; ref must be fully qualified
// (e.g. "refs/heads/feature/x"). A nil return means the name is syntactically
// valid.
func CheckRefFormat(ref string) error {
	ok, err := exitOK("check-ref-format", ref)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("invalid ref name: %s", ref)
	}
	return nil
}

// Repo is a git repository (or working tree) rooted at Dir.
type Repo struct {
	Dir string
}

// Open binds a Repo to a directory. No validation is performed here.
func Open(dir string) Repo { return Repo{Dir: dir} }

func (r Repo) run(args ...string) (string, error) {
	return run(append([]string{"-C", r.Dir}, args...)...)
}

func (r Repo) exitOK(args ...string) (bool, error) {
	return exitOK(append([]string{"-C", r.Dir}, args...)...)
}

// Run executes an arbitrary `git -C <dir> <args...>` and returns trimmed
// stdout. Prefer the named helpers; this exists for one-off queries.
func (r Repo) Run(args ...string) (string, error) {
	out, err := r.run(args...)
	return strings.TrimSpace(out), err
}

// IsWorkTree reports whether Dir is inside a git working tree.
func (r Repo) IsWorkTree() (bool, error) {
	out, err := r.run("rev-parse", "--is-inside-work-tree")
	if err != nil {
		if isCleanNonZero(err) {
			return false, nil
		}
		return false, err
	}
	return strings.TrimSpace(out) == "true", nil
}

// IsBare reports whether Dir is a bare repository.
func (r Repo) IsBare() (bool, error) {
	out, err := r.run("rev-parse", "--is-bare-repository")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) == "true", nil
}

// HasCommit reports whether HEAD resolves to a commit (false for an unborn
// branch).
func (r Repo) HasCommit() (bool, error) {
	return r.exitOK("rev-parse", "--verify", "--quiet", "HEAD")
}

// Ref is one row of ForEachRef.
type Ref struct {
	Refname     string // e.g. refs/heads/main
	ObjectShort string // short object name
	Short       string // e.g. main, origin/main
	Upstream    string // upstream short name, may be empty
}

// ForEachRef lists refs under the given patterns. refs/remotes/*/HEAD is
// dropped.
func (r Repo) ForEachRef(patterns ...string) ([]Ref, error) {
	args := append([]string{
		"for-each-ref",
		"--format=%(refname)%09%(objectname:short)%09%(refname:short)%09%(upstream:short)",
	}, patterns...)
	out, err := r.run(args...)
	if err != nil {
		return nil, err
	}
	var refs []Ref
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		for len(cols) < 4 {
			cols = append(cols, "")
		}
		if strings.HasSuffix(cols[0], "/HEAD") && strings.HasPrefix(cols[0], "refs/remotes/") {
			continue
		}
		refs = append(refs, Ref{
			Refname:     cols[0],
			ObjectShort: cols[1],
			Short:       cols[2],
			Upstream:    cols[3],
		})
	}
	return refs, sc.Err()
}

// ShowRefVerify reports whether a fully-qualified ref exists locally.
func (r Repo) ShowRefVerify(ref string) (bool, error) {
	return r.exitOK("show-ref", "--verify", "--quiet", ref)
}

// Worktree is one entry of `git worktree list --porcelain`.
type Worktree struct {
	Path     string
	Head     string
	Branch   string // fully-qualified, e.g. refs/heads/main; empty if detached
	Bare     bool
	Detached bool
}

// WorktreeList parses `git worktree list --porcelain`.
func (r Repo) WorktreeList() ([]Worktree, error) {
	out, err := r.run("worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var (
		list []Worktree
		cur  Worktree
		have bool
	)
	flush := func() {
		if have {
			list = append(list, cur)
		}
		cur = Worktree{}
		have = false
	}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			flush()
		case strings.HasPrefix(line, "worktree "):
			have = true
			cur.Path = strings.TrimPrefix(line, "worktree ")
		case strings.HasPrefix(line, "HEAD "):
			cur.Head = strings.TrimPrefix(line, "HEAD ")
		case strings.HasPrefix(line, "branch "):
			cur.Branch = strings.TrimPrefix(line, "branch ")
		case line == "bare":
			cur.Bare = true
		case line == "detached":
			cur.Detached = true
		}
	}
	flush()
	return list, sc.Err()
}

// WorktreeAdd creates branch from base and checks it out at dir in one step.
func (r Repo) WorktreeAdd(dir, branch, base string) error {
	_, err := r.run("worktree", "add", "-b", branch, dir, base)
	return err
}

// WorktreeAddExisting checks an existing branch out into a new worktree at dir.
// Unlike WorktreeAdd it does not create the branch — it is the inverse of
// WorktreeRemove for a Work whose branch ref still exists (the archive
// compensation path; the branch is never deleted, FR-014).
func (r Repo) WorktreeAddExisting(dir, branch string) error {
	_, err := r.run("worktree", "add", dir, branch)
	return err
}

// WorktreeAddTracking creates a local branch that tracks remoteRef and checks
// it out at dir in one step. Naming the remote-tracking ref explicitly, rather
// than letting git guess it from the branch name, keeps the result
// deterministic when more than one remote carries a branch of that name.
func (r Repo) WorktreeAddTracking(dir, branch, remoteRef string) error {
	_, err := r.run("worktree", "add", "--track", "-b", branch, dir, remoteRef)
	return err
}

// WorktreeRemove force-removes a linked worktree.
func (r Repo) WorktreeRemove(dir string) error {
	_, err := r.run("worktree", "remove", "--force", dir)
	return err
}

// WorktreePrune runs `git worktree prune`, clearing administrative entries for
// worktrees whose directory has been deleted from disk.
func (r Repo) WorktreePrune() error {
	_, err := r.run("worktree", "prune")
	return err
}

// StatusPorcelain returns the output of `git -C <Dir> status --porcelain`. Dir
// is a working tree (a Work's worktree/). Empty output means the tree is clean.
func (r Repo) StatusPorcelain() (string, error) {
	out, err := r.run("status", "--porcelain")
	if err != nil {
		return "", err
	}
	return out, nil
}

// IsDirty reports whether the working tree at Dir has any uncommitted tracked
// change or any untracked file — i.e. `git status --porcelain` produces any
// output (research R7). An untracked-only tree is dirty.
func (r Repo) IsDirty() (bool, error) {
	out, err := r.StatusPorcelain()
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

// IsDirtyReadOnly is IsDirty for scans that must leave the repository exactly
// as found. Plain `git status` may refresh and rewrite the index's stat cache;
// GIT_OPTIONAL_LOCKS=0 stops that. The variable rather than --no-optional-locks
// because git older than 2.15 ignores the variable but rejects the flag, and a
// failed scan would be read as a clean worktree.
func (r Repo) IsDirtyReadOnly() (bool, error) {
	out, err := runEnv([]string{"GIT_OPTIONAL_LOCKS=0"}, "-C", r.Dir, "status", "--porcelain")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

// SourceRepoOf returns the path to the main repository a linked worktree
// belongs to, resolved from the worktree's common git directory. It works only
// while the worktree directory still exists on disk; a removed or moved worktree
// returns an error. The result is the directory that contains the common ".git"
// (or, for a bare source, the ".git" directory's parent).
func SourceRepoOf(worktreeDir string) (string, error) {
	out, err := run("-C", worktreeDir, "rev-parse", "--git-common-dir")
	if err != nil {
		return "", err
	}
	common := strings.TrimSpace(out)
	if !filepath.IsAbs(common) {
		common = filepath.Join(worktreeDir, common)
	}
	return filepath.Dir(filepath.Clean(common)), nil
}

// BranchDelete force-deletes a local branch.
func (r Repo) BranchDelete(name string) error {
	_, err := r.run("branch", "-D", name)
	return err
}

// RevParse resolves a revision to its full object name.
func (r Repo) RevParse(rev string) (string, error) {
	out, err := r.run("rev-parse", rev)
	return strings.TrimSpace(out), err
}

// CurrentBranch returns the checked-out branch's short name, or "HEAD" when
// detached.
func (r Repo) CurrentBranch() (string, error) {
	out, err := r.run("rev-parse", "--abbrev-ref", "HEAD")
	return strings.TrimSpace(out), err
}

// MergeBase returns the best common ancestor of two revisions.
func (r Repo) MergeBase(a, b string) (string, error) {
	out, err := r.run("merge-base", a, b)
	return strings.TrimSpace(out), err
}

// Remotes lists the configured remote names (`git remote`).
func (r Repo) Remotes() ([]string, error) {
	out, err := r.run("remote")
	if err != nil {
		return nil, err
	}
	var names []string
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" {
			names = append(names, line)
		}
	}
	return names, sc.Err()
}

// FetchURLs returns every fetch URL configured for the named remote, in Git's
// order.
func (r Repo) FetchURLs(name string) ([]string, error) {
	out, err := r.run("remote", "get-url", "--all", name)
	if err != nil {
		return nil, err
	}
	var urls []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			urls = append(urls, line)
		}
	}
	return urls, nil
}

// RemoteURL returns the fetch URL configured for the named remote. ok is
// false when the remote does not exist (a clean non-zero exit), distinguished
// from an operational failure (err != nil).
func (r Repo) RemoteURL(name string) (url string, ok bool, err error) {
	out, err := r.run("remote", "get-url", name)
	if err != nil {
		if isCleanNonZero(err) {
			return "", false, nil
		}
		return "", false, err
	}
	return strings.TrimSpace(out), true, nil
}

// RootCommits returns every root commit (a commit with no parents) reachable
// from HEAD (`git rev-list --max-parents=0 HEAD`). A repository with a linear
// history has exactly one; a merge of unrelated histories may have more.
func (r Repo) RootCommits() ([]string, error) {
	out, err := r.run("rev-list", "--max-parents=0", "HEAD")
	if err != nil {
		return nil, err
	}
	var hashes []string
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" {
			hashes = append(hashes, line)
		}
	}
	return hashes, sc.Err()
}

// IsShallow reports whether the repository is a shallow clone.
func (r Repo) IsShallow() (bool, error) {
	out, err := r.run("rev-parse", "--is-shallow-repository")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) == "true", nil
}

// DiscoverRepoRoot resolves the repository root containing cwd
// (`git -C cwd rev-parse --show-toplevel`). It is distinct from SourceRepoOf,
// which resolves a Work's worktree to its source repository — this resolves
// "the repository associated with a directory" for callers like
// `work convention` that run from any clone.
func DiscoverRepoRoot(cwd string) (string, error) {
	out, err := run("-C", cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// Clone runs a shallow clone of source into dest and returns the cloned
// HEAD's full object name — the pinned reference a remote plugin install
// records (research R3).
func Clone(source, dest string) (headSHA string, err error) {
	if _, err := run("clone", "--depth", "1", source, dest); err != nil {
		return "", err
	}
	out, err := run("-C", dest, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}
