package backlog

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/ipc"
)

// Page size bounds.
const (
	DefaultLimit = 50
	MaxLimit     = 100
)

// Page is one validated page. Next is an opaque continuation, empty when the
// list is exhausted.
type Page struct {
	Items []ipc.BacklogItem
	Next  string
}

type cursorEnvelope struct {
	Query  string `json:"q"`
	Cursor string `json:"c"`
}

// queryDigest binds a continuation to everything that shapes its result set.
func (s *Service) queryDigest(v View, search string) string {
	b, _ := json.Marshal([]any{
		s.Repo.Key, s.Repo.Context, v.Ref, v.Provider.Component.Revision, v.Config, v.Provider.RepoConfig, search,
	})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:16])
}

// ListPage retrieves one page of v. cursor is a Page.Next of the same view and
// search, or empty for the first page. Items repeated within a page keep their
// first occurrence; repetition across pages is the caller's to remove.
func (s *Service) ListPage(ctx context.Context, v View, limit int, cursor, search string) (Page, error) {
	if limit < 1 || limit > MaxLimit {
		return Page{}, diag.Newf(diag.Usage, "--limit must be between 1 and %d", MaxLimit)
	}
	if search != "" && !v.RemoteSearch {
		return Page{}, diag.New(diag.Usage, "this view does not support remote search; list without --search and filter the results")
	}
	if !v.Available() {
		return Page{}, diag.New(diag.BacklogUnavailable, "the view is hidden or its configuration is invalid")
	}
	digest := s.queryDigest(v, search)
	var providerCursor *string
	if cursor != "" {
		var env cursorEnvelope
		b, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil || json.Unmarshal(b, &env) != nil || env.Query != digest || env.Cursor == "" {
			return Page{}, diag.New(diag.BacklogCursorInvalid, "the continuation does not belong to this query; request the first page again")
		}
		providerCursor = &env.Cursor
	}
	var resp ipc.BacklogListResponse
	res, err := s.invoke(ctx, v.Provider.Component, ipc.BacklogListInput{
		Operation: ipc.BacklogList, Repository: s.Repo.Context, RepositoryConfig: v.Provider.RepoConfig,
		View: v.Ref.View, ViewConfig: v.Config, Limit: limit, Cursor: providerCursor, Search: search,
	}, &resp)
	if ctx.Err() != nil {
		return Page{}, diag.Wrap(diag.Cancelled, ctx.Err(), "cancelled")
	}
	if err != nil {
		return Page{}, diag.Wrap(diag.BacklogProviderFailed, debugCause(err, res), failureText(res, err))
	}
	if resp.Status != ipc.BacklogOK {
		text, ok := statusText[resp.Status]
		if !ok {
			text = "The provider returned an unknown status."
		}
		return Page{}, diag.Wrap(diag.BacklogProviderFailed, debugCause(nil, res), text)
	}
	invalid := func(why string) (Page, error) {
		return Page{}, diag.New(diag.BacklogProviderFailed, "The provider returned "+why+".")
	}
	if len(resp.Items) > limit {
		return invalid("more items than requested")
	}
	page := Page{Items: []ipc.BacklogItem{}}
	seen := map[string]bool{}
	for _, it := range resp.Items {
		if it.ID == "" || !printable(it.ID) || strings.TrimSpace(it.Title) == "" || !validURL(it.URL) {
			return invalid("an invalid item")
		}
		if seen[it.ID] {
			continue
		}
		seen[it.ID] = true
		it.Title, it.Metadata = safe(it.Title), safe(it.Metadata)
		page.Items = append(page.Items, it)
	}
	if next := resp.NextCursor; next != nil {
		if *next == "" || (providerCursor != nil && *next == *providerCursor) {
			return invalid("a continuation that does not progress")
		}
		b, _ := json.Marshal(cursorEnvelope{digest, *next})
		page.Next = base64.RawURLEncoding.EncodeToString(b)
	}
	return page, nil
}

func validURL(raw string) bool {
	if !printable(raw) || strings.ContainsRune(raw, ' ') {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil
}
