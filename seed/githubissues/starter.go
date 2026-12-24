package githubissues

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
)

var issueRE = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9][A-Za-z0-9-]*)/([A-Za-z0-9._-]+)/issues/([0-9]+)/?$`)

// Start turns an issue URL into a repository reference carrying the
// github.issue link. Pull requests are rejected.
func Start(ctx context.Context, gh Runner, stdin io.Reader, stdout io.Writer) error {
	var in struct {
		Arg string `json:"arg"`
	}
	if err := json.NewDecoder(stdin).Decode(&in); err != nil {
		return errors.New("invalid input: not a JSON object")
	}
	m := issueRE.FindStringSubmatch(in.Arg)
	if m == nil {
		return errors.New("not a GitHub issue URL")
	}
	get := func(endpoint string, out any) error {
		raw, err := gh(ctx, nil, "api", "--hostname", "github.com", endpoint)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, out)
	}
	var issue struct {
		HTMLURL     string          `json:"html_url"`
		PullRequest json.RawMessage `json:"pull_request"`
	}
	base := "repos/" + m[1] + "/" + m[2]
	if err := get(base+"/issues/"+m[3], &issue); err != nil {
		return fmt.Errorf("cannot read the issue: %w", err)
	}
	if issue.PullRequest != nil || issue.HTMLURL == "" {
		return errors.New("the URL does not name an issue")
	}
	var repo struct {
		Name     string `json:"name"`
		CloneURL string `json:"clone_url"`
	}
	if err := get(base, &repo); err != nil {
		return fmt.Errorf("cannot read the repository: %w", err)
	}
	return json.NewEncoder(stdout).Encode(map[string]any{
		"repository": map[string]any{"git_fetch_urls": []string{repo.CloneURL}, "name": repo.Name},
		"links":      map[string]string{"github.issue": issue.HTMLURL},
	})
}
