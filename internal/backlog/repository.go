// Package backlog discovers backlog providers for a repository, computes its
// effective views, retrieves pages and publishes per-repository settings. It is
// independent of Cobra and of terminal presentation.
package backlog

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gustaborges/work/internal/gitx"
	"github.com/gustaborges/work/internal/ipc"
	"github.com/gustaborges/work/internal/repoidentity"
)

// Repository is the selected clone. Key is shared by every clone with the same
// repository identity and keys stored settings.
type Repository struct {
	Key     string
	Context ipc.BacklogRepository
}

// OpenRepository reads the identity and fetch URLs of the clone at path: origin
// first, then the other remotes by name. Credentials are removed from URLs, and
// a URL they cannot be removed from is left out.
func OpenRepository(path string) (Repository, error) {
	g := gitx.Open(path)
	identity, err := repoidentity.Identify(g)
	if err != nil {
		return Repository{}, err
	}
	names, err := g.Remotes()
	if err != nil {
		return Repository{}, err
	}
	slices.Sort(names)
	if i := slices.Index(names, "origin"); i > 0 {
		names = append([]string{"origin"}, slices.Delete(names, i, i+1)...)
	}
	urls := []string{}
	for _, name := range names {
		all, err := g.FetchURLs(name)
		if err != nil {
			return Repository{}, err
		}
		for _, u := range all {
			if clean := sanitizeURL(u); clean != "" {
				urls = append(urls, clean)
			}
		}
	}
	sum := sha256.Sum256([]byte(identity))
	return Repository{
		Key:     "sha256:" + hex.EncodeToString(sum[:]),
		Context: ipc.BacklogRepository{Path: path, Name: repositoryName(g), GitFetchURLs: urls},
	}, nil
}

// repositoryName is the main checkout's directory name, so that a linked
// worktree, such as a Work, does not name the repository after itself.
func repositoryName(g gitx.Repo) string {
	if common, err := g.Run("rev-parse", "--git-common-dir"); err == nil {
		common = strings.TrimSpace(common)
		if !filepath.IsAbs(common) {
			common = filepath.Join(g.Dir, common)
		}
		// Submodules and bare sources keep their Git directory elsewhere.
		if filepath.Base(common) == ".git" {
			return filepath.Base(filepath.Dir(common))
		}
	}
	return filepath.Base(g.Dir)
}

// sanitizeURL drops the user information, query and fragment of a URL with a
// scheme, and returns "" when it cannot tell where a secret ends. SCP-like
// endpoints carry no secret and pass through.
func sanitizeURL(raw string) string {
	if !strings.Contains(raw, "://") {
		return raw
	}
	u, err := url.Parse(raw)
	// An unescaped "#" or "?" in a password moves the "@" out of the authority.
	if err != nil || (u.Host == "" && strings.Contains(raw, "@")) || strings.Contains(u.Fragment+u.RawQuery, "@") {
		return ""
	}
	if u.Host == "" {
		return raw
	}
	if u.Scheme != "ssh" {
		u.User = nil
	} else if u.User != nil {
		u.User = url.User(u.User.Username())
	}
	u.RawQuery, u.Fragment = "", ""
	return u.String()
}
