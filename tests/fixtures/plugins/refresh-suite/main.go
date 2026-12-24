// Command refresh-suite is the Linker fixture behind the refresh scenarios. One
// binary plays both Linkers (linker, linker2), picked from its executable name.
//
// WORK_FIXTURE_SCRIPT names a JSON file, re-read on every launch, that tells
// each Linker what to answer per branch; a branch it does not name is omitted
// from the response, which means nothing was found. An answer whose value would
// replace a link that may not be replaced is swapped for its "otherwise" entry,
// as a real Linker would describe the saved link. WORK_FIXTURE_LOG, when set,
// receives one {role, stdin} JSON line per launch.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type script struct {
	// Mode replaces the response: "exit1", "garbage" or "hang".
	Mode    string `json:"mode"`
	DelayMS int    `json:"delay_ms"`
	// WaitFor holds the response back until that file exists.
	WaitFor string `json:"wait_for"`
	// Ready, when set, is created once the request has been read.
	Ready    string                    `json:"ready"`
	Branches map[string]map[string]any `json:"branches"`
}

func main() {
	role := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	if err := run(role); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", role, err)
		os.Exit(1)
	}
}

func run(role string) error {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	if path := os.Getenv("WORK_FIXTURE_LOG"); path != "" {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		line, _ := json.Marshal(map[string]any{"role": role, "stdin": json.RawMessage(data)})
		_, err = fmt.Fprintf(f, "%s\n", line)
		f.Close()
		if err != nil {
			return err
		}
	}
	all := map[string]script{}
	if path := os.Getenv("WORK_FIXTURE_SCRIPT"); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(b, &all); err != nil {
			return err
		}
	}
	s := all[role]
	if s.Ready != "" {
		if err := os.WriteFile(s.Ready, []byte("ready"), 0o600); err != nil {
			return err
		}
	}
	for s.WaitFor != "" {
		if _, err := os.Stat(s.WaitFor); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(time.Duration(s.DelayMS) * time.Millisecond)
	switch s.Mode {
	case "exit1":
		return fmt.Errorf("simulated failure")
	case "garbage":
		_, err := io.WriteString(os.Stdout, "not json")
		return err
	case "hang":
		time.Sleep(time.Hour)
		return nil
	}
	var in struct {
		Items []struct {
			ID         string         `json:"id"`
			Value      string         `json:"value"`
			MayReplace bool           `json:"may_replace"`
			Inputs     map[string]any `json:"inputs"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return err
	}
	items := []map[string]any{}
	for _, item := range in.Items {
		branch, _ := item.Inputs["branch"].(string)
		answer, ok := s.Branches[branch]
		if !ok {
			continue
		}
		if value, _ := answer["value"].(string); value != "" && item.Value != "" && value != item.Value && !item.MayReplace {
			if answer, ok = answer["otherwise"].(map[string]any); !ok {
				continue
			}
		}
		out := map[string]any{"id": item.ID}
		for k, v := range answer {
			if k != "otherwise" {
				out[k] = v
			}
		}
		items = append(items, out)
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"items": items})
}
