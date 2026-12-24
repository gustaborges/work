package review

import (
	"context"
	"slices"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/gitx"
)

// Source says where a pull request's commits are.
type Source struct {
	// URLs are the addresses of the target repository the Starter declared.
	URLs         []string
	HeadRef      string
	TargetBranch string
}

// Commits are the points of a review, as full object names. Base is where the
// head diverged from the target branch.
type Commits struct {
	Head, Target, Base string
}

// Fetch obtains the head and target branch of src into private refs of repo,
// named after key, and resolves them. Declared addresses are reached through the
// clone's remote that has one of them, so the user's access is reused.
//
// The refs keep the commits alive until release is called, which the caller does
// once something else refers to them. On error nothing is left behind.
func Fetch(ctx context.Context, repo gitx.Repo, key string, src Source) (commits Commits, release func(), err error) {
	head, target := "refs/work/reviews/"+key+"/head", "refs/work/reviews/"+key+"/target"
	release = func() {
		_ = repo.DeleteRef(head)
		_ = repo.DeleteRef(target)
	}
	fail := func(err error) (Commits, func(), error) {
		release()
		if ctx.Err() != nil {
			return Commits{}, nil, diag.Wrap(diag.Cancelled, ctx.Err(), "review cancelled")
		}
		return Commits{}, nil, err
	}
	unfetched := func(cause error) error {
		return diag.Wrap(diag.ReviewFetchFailed, cause, "could not fetch the pull request's head and target branch").
			WithSummary("The pull request could not be fetched.").
			WithHint("Check your connection and access to the repository, and that the branches still exist.")
	}

	sources, err := fetchSources(repo, src.URLs)
	if err != nil {
		return fail(unfetched(err))
	}
	for _, source := range sources {
		err = repo.FetchRefs(ctx, source, "+"+src.HeadRef+":"+head, "+refs/heads/"+src.TargetBranch+":"+target)
		if err == nil || ctx.Err() != nil {
			break
		}
	}
	if err != nil || ctx.Err() != nil {
		return fail(unfetched(err))
	}

	if commits.Head, err = repo.RevParse(head + "^{commit}"); err != nil {
		return fail(unfetched(err))
	}
	if commits.Target, err = repo.RevParse(target + "^{commit}"); err != nil {
		return fail(unfetched(err))
	}
	if commits.Base, err = repo.MergeBase(commits.Head, commits.Target); err != nil {
		return fail(diag.Wrap(diag.ReviewFetchFailed, err, "the pull request and its target branch share no history").
			WithSummary("The pull request and its target branch share no history.").
			WithHint("If the clone is shallow, run `git fetch --unshallow` in it and retry."))
	}
	return commits, release, nil
}

// fetchSources orders what to fetch from: the first remote holding one of urls;
// without one, each url as declared; with no urls, origin.
func fetchSources(repo gitx.Repo, urls []string) ([]string, error) {
	if len(urls) == 0 {
		return []string{"origin"}, nil
	}
	remotes, err := repo.Remotes()
	if err != nil {
		return nil, err
	}
	for _, remote := range remotes {
		have, err := repo.FetchURLs(remote)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(have, func(u string) bool { return slices.Contains(urls, u) }) {
			return []string{remote}, nil
		}
	}
	return urls, nil
}
