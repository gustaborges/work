package githubissues

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/gustaborges/work/internal/ipc"
)

func repo(urls ...string) ipc.BacklogRepository {
	return ipc.BacklogRepository{Path: "/r", Name: "r", GitFetchURLs: urls}
}

func fake(out string, err error, body *string) Runner {
	return func(_ context.Context, stdin []byte, _ ...string) ([]byte, error) {
		if body != nil {
			*body = string(stdin)
		}
		return []byte(out), err
	}
}

func TestRepositories(t *testing.T) {
	got := Repositories([]string{
		"https://github.com/acme/app.git", "git@github.com:acme/app", "ssh://git@github.com:22/acme/fork.git",
		"https://gitlab.com/acme/app", "https://github.com.evil.example/a/b",
	})
	if want := []string{"acme/app", "acme/fork"}; !slices.Equal(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
}

func TestDiscoverStatuses(t *testing.T) {
	ctx := context.Background()
	discover := func(err error, config string, urls ...string) string {
		return Discover(ctx, fake("", err, nil), ipc.BacklogDiscoverInput{Repository: repo(urls...), RepositoryConfig: json.RawMessage(config)}).Status
	}
	a, b := "https://github.com/acme/a", "https://github.com/acme/b"
	for name, tc := range map[string]struct{ got, want string }{
		"applicable":  {discover(nil, `{}`, a), ipc.BacklogApplicable},
		"other host":  {discover(nil, `{}`, "https://gitlab.com/a/b"), ipc.BacklogInapplicable},
		"two remotes": {discover(nil, `{}`, a, b), ipc.BacklogConfigurationInvalid},
		"mapped":      {discover(nil, `{"repository":"acme/b"}`, a, b), ipc.BacklogApplicable},
		"no gh":       {discover(errMissingGH, `{}`, a), ipc.BacklogDependencyUnavailable},
		"no auth":     {discover(errAuth, `{}`, a), ipc.BacklogAuthenticationRequired},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: %s, want %s", name, tc.got, tc.want)
		}
	}
}

func TestListScopesSearchAndPages(t *testing.T) {
	var body string
	response := `{"data":{"search":{"pageInfo":{"hasNextPage":true,"endCursor":"c2"},"nodes":[{"number":7,"title":"Fix","url":"https://github.com/acme/a/issues/7","labels":{"nodes":[{"name":"bug"}]}},{}]}}}`
	cursor := "c1"
	got := List(context.Background(), fake(response, nil, &body), ipc.BacklogListInput{
		Repository: repo("https://github.com/acme/a"), ViewConfig: json.RawMessage(`{"assignee":"me"}`),
		Limit: 2, Cursor: &cursor, Search: `x" repo:other/b`,
	})
	if got.Status != ipc.BacklogOK || len(got.Items) != 1 || got.Items[0].ID != "7" || got.Items[0].Metadata != "bug" || got.NextCursor == nil || *got.NextCursor != "c2" {
		t.Fatalf("%+v", got)
	}
	var sent struct {
		Variables map[string]any `json:"variables"`
	}
	if err := json.Unmarshal([]byte(body), &sent); err != nil {
		t.Fatal(err)
	}
	q := sent.Variables["q"].(string)
	if !strings.HasPrefix(q, "repo:acme/a is:issue") || !strings.Contains(q, "assignee:@me") || !strings.HasSuffix(q, `"x " "repo:other/b"`) || sent.Variables["cursor"] != "c1" {
		t.Fatalf("query %q variables %v", q, sent.Variables)
	}
}

func TestStartRejectsPullRequests(t *testing.T) {
	in := `{"arg":"https://github.com/acme/a/issues/7"}`
	var out bytes.Buffer
	err := Start(context.Background(), fake(`{"html_url":"u","pull_request":{}}`, nil, nil), strings.NewReader(in), &out)
	if err == nil || out.Len() != 0 {
		t.Fatalf("err=%v out=%s", err, out.String())
	}
	err = Start(context.Background(), fake(`{"html_url":"https://github.com/acme/a/issues/7","name":"a","clone_url":"https://github.com/acme/a.git"}`, nil, nil), strings.NewReader(in), &out)
	if err != nil || !strings.Contains(out.String(), `"github.issue"`) {
		t.Fatalf("err=%v out=%s", err, out.String())
	}
}
