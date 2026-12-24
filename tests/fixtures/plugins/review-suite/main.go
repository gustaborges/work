// Command review-suite is the fixture behind the review scenarios. One binary
// plays every component, picked from its executable name.
//
// The Starter answers for links like https://forge.test/owner/repo/pull/7.
// WORK_FIXTURE_REMOTE is the address of the target repository. WORK_FIXTURE_REVIEW
// set to "none" offers no review, and to "incomplete" omits head_ref.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func main() {
	role := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	if err := run(role); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", role, err)
		os.Exit(1)
	}
}

func run(role string) error {
	switch role {
	case "starter":
		return starter()
	}
	return fmt.Errorf("unknown role")
}

func input(into any) error {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

func starter() error {
	var in struct {
		Arg string `json:"arg"`
	}
	if err := input(&in); err != nil {
		return err
	}
	number := path.Base(in.Arg)
	review := map[string]any{
		"links":         map[string]string{"scm.pull_request": in.Arg},
		"meta":          map[string]any{"scm.pull_request.title": "Add link descriptions", "scm.pull_request.author": "octocat"},
		"repository":    map[string]any{"git_fetch_urls": []string{os.Getenv("WORK_FIXTURE_REMOTE")}, "name": "repo"},
		"name":          "pr-" + number,
		"head_ref":      "refs/pull/" + number + "/head",
		"head_branch":   "feature/x",
		"target_branch": "main",
	}
	modes := []string{"review"}
	switch os.Getenv("WORK_FIXTURE_REVIEW") {
	case "none":
		modes = []string{"fork"}
	case "incomplete":
		delete(review, "head_ref")
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{
		"repository":  map[string]any{"name": "repo"},
		"start_modes": modes,
		"modes":       map[string]any{"review": review},
	})
}
