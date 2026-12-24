package gitx

import (
	"context"
	"path/filepath"
	"strings"
)

// FetchRefs fetches refspecs from source, a remote name or URL, without a
// terminal prompt or tags. No remote-tracking branch is updated, so the only
// refs written are the refspecs' destinations.
func (r Repo) FetchRefs(ctx context.Context, source string, refspecs ...string) error {
	args := []string{"fetch", "--quiet", "--no-tags", "--no-prune", "--no-recurse-submodules", "--refmap=", "--", source}
	_, err := runCtx(ctx, r.Dir, append(args, refspecs...)...)
	return err
}

// DeleteRef removes a fully-qualified ref. A missing ref is not an error.
func (r Repo) DeleteRef(ref string) error {
	_, err := r.run("update-ref", "-d", ref)
	return err
}

// WorktreeAddDetached checks commit out into a new worktree at dir without
// creating or moving any branch. It takes over a registration left behind by a
// worktree that was at dir and no longer exists.
func (r Repo) WorktreeAddDetached(dir, commit string) error {
	_, err := r.run("worktree", "add", "--force", "--detach", dir, commit)
	return err
}

// CommonDir is the git directory shared by every worktree of the repository
// containing Dir.
func (r Repo) CommonDir() (string, error) {
	out, err := r.run("rev-parse", "--git-common-dir")
	if err != nil {
		return "", err
	}
	common := strings.TrimSpace(out)
	if !filepath.IsAbs(common) {
		common = filepath.Join(r.Dir, common)
	}
	return filepath.Clean(common), nil
}
