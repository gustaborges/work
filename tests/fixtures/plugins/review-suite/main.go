// Command review-suite is the fixture behind the review scenarios. One binary
// plays every component, picked from its executable name.
//
// The Starter answers for links like https://forge.test/owner/repo/pull/7.
// WORK_FIXTURE_REMOTE is the address of the target repository. WORK_FIXTURE_REVIEW
// set to "none" offers no review, and to "incomplete" omits head_ref.
//
// The manifest holds only the Starter; tests add the other components. A name
// starting with "reviewer" is a reviewer, one ending in "-importer" writes a file
// named after it and one ending in "-linker" finds a ticket or, asked about a
// saved link, reports the status WORK_FIXTURE_STATUS holds. WORK_FIXTURE_FAIL
// names an Importer that fails. WORK_FIXTURE_REVIEWER makes the reviewer "fail",
// "read" a line, catch an "interrupt" or "wait" until WORK_FIXTURE_RELEASE exists.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	role := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	if err := run(role); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", role, err)
		os.Exit(1)
	}
}

func run(role string) error {
	switch {
	case role == "starter":
		return starter()
	case strings.HasPrefix(role, "reviewer"):
		return reviewer(role)
	case strings.HasSuffix(role, "-importer"):
		return importer(strings.TrimSuffix(role, "-importer"))
	case strings.HasSuffix(role, "-linker"):
		return linker()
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

// reviewer reports where it was opened and with what, then behaves as asked.
func reviewer(role string) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	fmt.Printf("%s: opened in %s with %q\n", role, dir, os.Args[1:])
	switch os.Getenv("WORK_FIXTURE_REVIEWER") {
	case "fail":
		os.Exit(1)
	case "read":
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			return err
		}
		fmt.Printf("%s: read %q\n", role, strings.TrimSpace(line))
	case "interrupt":
		caught := make(chan os.Signal, 1)
		signal.Notify(caught, os.Interrupt)
		fmt.Printf("%s: waiting\n", role)
		<-caught
		fmt.Printf("%s: caught the interrupt\n", role)
	case "wait":
		release := os.Getenv("WORK_FIXTURE_RELEASE")
		if err := os.WriteFile(release+".ready", nil, 0o644); err != nil {
			return err
		}
		for range 600 {
			if _, err := os.Stat(release); err == nil {
				return nil
			}
			time.Sleep(100 * time.Millisecond)
		}
		return fmt.Errorf("never released")
	}
	return nil
}

func importer(name string) error {
	var in struct {
		OutputDir string `json:"output_dir"`
	}
	if err := input(&in); err != nil {
		return err
	}
	if os.Getenv("WORK_FIXTURE_FAIL") == name {
		return fmt.Errorf("simulated failure")
	}
	return os.WriteFile(filepath.Join(in.OutputDir, name+".txt"), []byte(name+"\n"), 0o644)
}

func linker() error {
	var in struct {
		Items []struct {
			ID    string `json:"id"`
			Value string `json:"value"`
		} `json:"items"`
	}
	if err := input(&in); err != nil {
		return err
	}
	answers := []map[string]any{}
	for _, item := range in.Items {
		answer := map[string]any{"id": item.ID, "value": "TICKET-1"}
		if item.Value != "" {
			status := os.Getenv("WORK_FIXTURE_STATUS")
			if status == "" {
				return fmt.Errorf("no status to report")
			}
			answer = map[string]any{"id": item.ID, "label": "#" + path.Base(item.Value), "status": map[string]any{
				"text": status, "tone": "neutral", "final": status == "merged" || status == "closed",
			}}
		}
		answers = append(answers, answer)
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"items": answers})
}
