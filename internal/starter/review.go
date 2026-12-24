package starter

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"unicode"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/gitx"
	"github.com/gustaborges/work/internal/work"
)

// Metadata keys a review shows about the pull request, when the Starter
// publishes them.
const (
	ReviewTitleKey  = "scm.pull_request.title"
	ReviewAuthorKey = "scm.pull_request.author"
)

// Repository names a repository the way any Starter response does.
type Repository struct {
	Path         string   `json:"path"`
	GitFetchURLs []string `json:"git_fetch_urls"`
	Name         string   `json:"name"`
	Query        string   `json:"query"`
}

// ReviewMode is what modes.review says a review needs, beyond the links and
// metadata every mode may carry. Repository is the target repository, which for
// a request from a fork is not the one holding its branch.
type ReviewMode struct {
	Repository   Repository
	Name         string
	HeadRef      string
	HeadBranch   string
	TargetBranch string

	// invalid names the first field whose JSON type was wrong. It is reported
	// only by ValidateReview, so that `work start` ignores it.
	invalid string
}

// Branch is what the pull request's head is called for the user: the branch,
// or the full ref when the Starter gives none.
func (m ReviewMode) Branch() string {
	if m.HeadBranch != "" {
		return m.HeadBranch
	}
	return m.HeadRef
}

// decodeReview reads the review-only fields of an already shape-checked modes
// payload.
func decodeReview(modes json.RawMessage) *ReviewMode {
	var entries map[string]map[string]json.RawMessage
	if json.Unmarshal(modes, &entries) != nil {
		return nil
	}
	fields, ok := entries["review"]
	if !ok {
		return nil
	}
	m := &ReviewMode{}
	for _, f := range []struct {
		name string
		into any
	}{
		{"repository", &m.Repository},
		{"name", &m.Name},
		{"head_ref", &m.HeadRef},
		{"head_branch", &m.HeadBranch},
		{"target_branch", &m.TargetBranch},
	} {
		raw := bytes.TrimSpace(fields[f.name])
		if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
			continue
		}
		if json.Unmarshal(raw, f.into) != nil && m.invalid == "" {
			m.invalid = f.name
		}
	}
	return m
}

// ValidateReview returns what the response says about a review. A Starter that
// does not offer review fails with review-unsupported; a missing or invalid
// required field fails with starter-response-invalid naming it. Call
// ValidateResponse first.
func ValidateReview(ref Reference) (ReviewMode, error) {
	if !slices.Contains(ref.StartModes, work.StartModeReview) {
		return ReviewMode{}, diag.New(diag.ReviewUnsupported, "the Starter does not support review").
			WithSummary("The Starter does not support review.").
			WithHint("Update the plugin that provides it, then retry.")
	}
	invalid := func(field string) (ReviewMode, error) {
		return ReviewMode{}, structurallyInvalid("the Starter returned a missing or invalid review field: %s", field)
	}
	m := ref.Review
	if m == nil {
		return invalid("modes.review")
	}
	merged := MergeMode(ref, work.StartModeReview)
	if merged.Links[work.ReviewLinkKey] == "" {
		return invalid(`links["` + work.ReviewLinkKey + `"]`)
	}
	if m.invalid != "" {
		return invalid(m.invalid)
	}
	repo := m.Repository
	if repo.Path == "" && repo.Name == "" && repo.Query == "" && len(repo.GitFetchURLs) == 0 {
		return invalid("repository")
	}
	if !strings.HasPrefix(m.HeadRef, "refs/") || gitx.CheckRefFormat(m.HeadRef) != nil {
		return invalid("head_ref")
	}
	if !validBranch(m.TargetBranch) {
		return invalid("target_branch")
	}
	if m.HeadBranch != "" && !validBranch(m.HeadBranch) {
		return invalid("head_branch")
	}
	for _, key := range []string{ReviewTitleKey, ReviewAuthorKey} {
		switch v := merged.Meta[key].(type) {
		case nil:
		case string:
			if strings.ContainsFunc(v, unicode.IsControl) {
				return invalid(`meta["` + key + `"]`)
			}
		default:
			return invalid(`meta["` + key + `"]`)
		}
	}
	return *m, nil
}

func validBranch(name string) bool {
	return name != "" && gitx.CheckRefFormat("refs/heads/"+name) == nil
}
