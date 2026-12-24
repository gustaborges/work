package ipc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// BacklogTimeout bounds one backlog provider call.
const BacklogTimeout = 30 * time.Second

// Backlog operations.
const (
	BacklogDiscover = "discover"
	BacklogList     = "list"
)

// Backlog response statuses. BacklogInapplicable is valid only for discover.
const (
	BacklogApplicable             = "applicable"
	BacklogOK                     = "ok"
	BacklogInapplicable           = "inapplicable"
	BacklogAuthenticationRequired = "authentication-required"
	BacklogConfigurationInvalid   = "configuration-invalid"
	BacklogDependencyUnavailable  = "dependency-unavailable"
	BacklogExecutionFailed        = "execution-failed"
)

// BacklogRepository describes the selected local clone to a provider. Fetch
// URLs carry no credentials.
type BacklogRepository struct {
	Path         string   `json:"path"`
	Name         string   `json:"name"`
	GitFetchURLs []string `json:"git_fetch_urls"`
}

// BacklogDiscoverInput is the stdin payload of a discover call.
type BacklogDiscoverInput struct {
	Operation        string            `json:"operation"`
	Repository       BacklogRepository `json:"repository"`
	RepositoryConfig json.RawMessage   `json:"repository_config"`
}

// BacklogViewDefinition is one view a provider offers.
type BacklogViewDefinition struct {
	ID           string          `json:"id"`
	Title        string          `json:"title"`
	Config       json.RawMessage `json:"config,omitempty"`
	RemoteSearch bool            `json:"remote_search"`
}

// BacklogDiscoverResponse is a provider's answer to discover.
type BacklogDiscoverResponse struct {
	Status             string                  `json:"status"`
	Views              []BacklogViewDefinition `json:"views,omitempty"`
	RepositorySchema   json.RawMessage         `json:"repository_schema,omitempty"`
	ViewSchema         json.RawMessage         `json:"view_schema,omitempty"`
	CustomViews        bool                    `json:"custom_views,omitempty"`
	CustomRemoteSearch bool                    `json:"custom_remote_search,omitempty"`
}

// BacklogListInput is the stdin payload of a list call. A nil Cursor asks for
// the first page.
type BacklogListInput struct {
	Operation        string            `json:"operation"`
	Repository       BacklogRepository `json:"repository"`
	RepositoryConfig json.RawMessage   `json:"repository_config"`
	View             string            `json:"view"`
	ViewConfig       json.RawMessage   `json:"view_config"`
	Limit            int               `json:"limit"`
	Cursor           *string           `json:"cursor"`
	Search           string            `json:"search,omitempty"`
}

// BacklogItem is one backlog entry. URL is what work start receives.
type BacklogItem struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Metadata string `json:"metadata,omitempty"`
}

// BacklogListResponse is a provider's answer to list.
type BacklogListResponse struct {
	Status     string        `json:"status"`
	Items      []BacklogItem `json:"items"`
	NextCursor *string       `json:"next_cursor,omitempty"`
}

// InvokeBacklog runs a backlog provider with in on stdin and decodes its single
// JSON object into out. The call ends after BacklogTimeout. A malformed or empty
// response wraps ErrInvalidResponse; the Result carries the stderr tail.
func InvokeBacklog(ctx context.Context, t Target, in, out any) (Result, error) {
	stdin, err := json.Marshal(in)
	if err != nil {
		return Result{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, BacklogTimeout)
	defer cancel()
	res, err := RunContext(ctx, t, stdin)
	if err != nil {
		return res, err
	}
	obj, err := decodeSingleObject(res.Stdout)
	if err != nil || obj == nil {
		return res, fmt.Errorf("ipc: backlog provider %s: %w", t, ErrInvalidResponse)
	}
	if err := json.Unmarshal(bytes.TrimSpace(res.Stdout), out); err != nil {
		return res, fmt.Errorf("ipc: backlog provider %s: %w: %v", t, ErrInvalidResponse, err)
	}
	return res, nil
}
