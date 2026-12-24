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
// first, then the other remotes by name. Credentials are removed from URLs.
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
			urls = append(urls, sanitizeURL(u))
		}
	}
	sum := sha256.Sum256([]byte(identity))
	return Repository{
		Key:     "sha256:" + hex.EncodeToString(sum[:]),
		Context: ipc.BacklogRepository{Path: path, Name: filepath.Base(path), GitFetchURLs: urls},
	}, nil
}

// sanitizeURL drops the user information, query and fragment of a URL with a
// scheme. SCP-like endpoints carry no secret and pass through.
func sanitizeURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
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
