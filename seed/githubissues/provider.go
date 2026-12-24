package githubissues

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gustaborges/work/internal/ipc"
)

var (
	remoteRE = regexp.MustCompile(`^(?:(?:https?|git|ssh)://(?:[^@/]+@)?github\.com(?::\d+)?/|(?:[^@/]+@)?github\.com:)([A-Za-z0-9][A-Za-z0-9-]*)/([A-Za-z0-9._-]+?)(?:\.git)?/?$`)
	repoRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+$`)
)

// repositorySchema and viewSchema are the settings a user may save.
var (
	repositorySchema = json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"repository":{"type":"string"}}}`)
	viewSchema       = json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"assignee":{"type":"string","enum":["any","me","none"]},"labels":{"type":"array","items":{"type":"string"}}}}`)
)

type viewConfig struct {
	Assignee string   `json:"assignee"`
	Labels   []string `json:"labels"`
}

const searchQuery = `query($q: String!, $limit: Int!, $cursor: String) {
  search(query: $q, type: ISSUE, first: $limit, after: $cursor) {
    pageInfo { hasNextPage endCursor }
    nodes { ... on Issue { number title url labels(first: 3) { nodes { name } } } }
  }
}`

// Repositories returns the distinct owner/name pairs of the github.com fetch
// URLs, in URL order.
func Repositories(fetchURLs []string) []string {
	var out []string
	for _, u := range fetchURLs {
		m := remoteRE.FindStringSubmatch(u)
		if m == nil {
			continue
		}
		name := m[1] + "/" + m[2]
		if !slices.ContainsFunc(out, func(n string) bool { return strings.EqualFold(n, name) }) {
			out = append(out, name)
		}
	}
	return out
}

// selectRepository picks the repository to list: the configured one, or the
// only recognized remote. status is empty on success.
func selectRepository(fetchURLs []string, config json.RawMessage) (repo, status string) {
	var c struct {
		Repository string `json:"repository"`
	}
	if len(config) > 0 && json.Unmarshal(config, &c) != nil {
		return "", ipc.BacklogConfigurationInvalid
	}
	found := Repositories(fetchURLs)
	switch {
	case len(found) == 0:
		return "", ipc.BacklogInapplicable
	case c.Repository != "":
		if !repoRE.MatchString(c.Repository) {
			return "", ipc.BacklogConfigurationInvalid
		}
		return c.Repository, ""
	case len(found) > 1:
		return "", ipc.BacklogConfigurationInvalid
	}
	return found[0], ""
}

func statusOf(err error) string {
	switch {
	case errors.Is(err, errMissingGH):
		return ipc.BacklogDependencyUnavailable
	case errors.Is(err, errAuth):
		return ipc.BacklogAuthenticationRequired
	}
	return ipc.BacklogExecutionFailed
}

// Discover reports the built-in views when the repository has a github.com
// remote and gh is usable.
func Discover(ctx context.Context, gh Runner, in ipc.BacklogDiscoverInput) ipc.BacklogDiscoverResponse {
	res := ipc.BacklogDiscoverResponse{RepositorySchema: repositorySchema, ViewSchema: viewSchema}
	if _, status := selectRepository(in.Repository.GitFetchURLs, in.RepositoryConfig); status != "" {
		res.Status = status
		return res
	}
	if _, err := gh(ctx, nil, "auth", "status", "--hostname", "github.com"); err != nil {
		res.Status = statusOf(err)
		if res.Status == ipc.BacklogExecutionFailed {
			res.Status = ipc.BacklogAuthenticationRequired
		}
		return res
	}
	res.Status, res.CustomViews, res.CustomRemoteSearch = ipc.BacklogApplicable, true, true
	res.Views = []ipc.BacklogViewDefinition{
		{ID: "open", Title: "Open issues", Config: json.RawMessage(`{}`), RemoteSearch: true},
		{ID: "assigned", Title: "Assigned to me", Config: json.RawMessage(`{"assignee":"me"}`), RemoteSearch: true},
		{ID: "unassigned", Title: "Unassigned issues", Config: json.RawMessage(`{"assignee":"none"}`), RemoteSearch: true},
	}
	return res
}

// quote makes text one literal search term, so it cannot add qualifiers that
// widen the query beyond the repository.
func quote(text string) string {
	return `"` + strings.NewReplacer(`"`, " ", `\`, " ").Replace(text) + `"`
}

func query(repo string, c viewConfig, search string) string {
	q := "repo:" + repo + " is:issue is:open sort:created-desc"
	switch c.Assignee {
	case "me":
		q += " assignee:@me"
	case "none":
		q += " no:assignee"
	}
	for _, l := range c.Labels {
		q += " label:" + quote(l)
	}
	for _, word := range strings.Fields(search) {
		q += " " + quote(word)
	}
	return q
}

// List returns one page of issues in creation order, newest first. GitHub's
// search stops after 1,000 results.
func List(ctx context.Context, gh Runner, in ipc.BacklogListInput) ipc.BacklogListResponse {
	fail := func(status string) ipc.BacklogListResponse {
		return ipc.BacklogListResponse{Status: status, Items: []ipc.BacklogItem{}}
	}
	repo, status := selectRepository(in.Repository.GitFetchURLs, in.RepositoryConfig)
	var c viewConfig
	if status != "" || (len(in.ViewConfig) > 0 && json.Unmarshal(in.ViewConfig, &c) != nil) {
		return fail(ipc.BacklogConfigurationInvalid)
	}
	vars := map[string]any{"q": query(repo, c, in.Search), "limit": in.Limit}
	if in.Cursor != nil {
		vars["cursor"] = *in.Cursor
	}
	body, _ := json.Marshal(map[string]any{"query": searchQuery, "variables": vars})
	raw, err := gh(ctx, body, "api", "graphql", "--hostname", "github.com", "--input", "-")
	if err != nil {
		return fail(statusOf(err))
	}
	var out struct {
		Errors []any `json:"errors"`
		Data   struct {
			Search struct {
				PageInfo struct {
					HasNextPage bool   `json:"hasNextPage"`
					EndCursor   string `json:"endCursor"`
				} `json:"pageInfo"`
				Nodes []struct {
					Number int    `json:"number"`
					Title  string `json:"title"`
					URL    string `json:"url"`
					Labels struct {
						Nodes []struct {
							Name string `json:"name"`
						} `json:"nodes"`
					} `json:"labels"`
				} `json:"nodes"`
			} `json:"search"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &out) != nil || len(out.Errors) > 0 {
		return fail(ipc.BacklogExecutionFailed)
	}
	res := ipc.BacklogListResponse{Status: ipc.BacklogOK, Items: []ipc.BacklogItem{}}
	for _, n := range out.Data.Search.Nodes {
		if n.Number == 0 {
			continue
		}
		var labels []string
		for _, l := range n.Labels.Nodes {
			labels = append(labels, l.Name)
		}
		res.Items = append(res.Items, ipc.BacklogItem{ID: strconv.Itoa(n.Number), Title: n.Title, URL: n.URL, Metadata: strings.Join(labels, ", ")})
	}
	if p := out.Data.Search.PageInfo; p.HasNextPage && p.EndCursor != "" {
		res.NextCursor = &p.EndCursor
	}
	return res
}

// ServeProvider handles one provider request from stdin.
func ServeProvider(ctx context.Context, gh Runner, stdin io.Reader, stdout io.Writer) error {
	data, err := io.ReadAll(stdin)
	if err != nil {
		return err
	}
	var head struct {
		Operation string `json:"operation"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return errors.New("invalid input: not a JSON object")
	}
	var out any
	switch head.Operation {
	case ipc.BacklogDiscover:
		var in ipc.BacklogDiscoverInput
		if err := json.Unmarshal(data, &in); err != nil {
			return err
		}
		out = Discover(ctx, gh, in)
	case ipc.BacklogList:
		var in ipc.BacklogListInput
		if err := json.Unmarshal(data, &in); err != nil {
			return err
		}
		out = List(ctx, gh, in)
	default:
		return fmt.Errorf("unknown operation %q", head.Operation)
	}
	return json.NewEncoder(stdout).Encode(out)
}
