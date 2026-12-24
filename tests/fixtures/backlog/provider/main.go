// Command provider is a deterministic backlog provider for tests. The view ID
// selects the behaviour: "open" pages five items (with one repeated identity),
// "broken-url" and "stuck" violate the protocol.
package main

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
)

func main() {
	var in map[string]any
	if json.NewDecoder(os.Stdin).Decode(&in) != nil {
		os.Exit(1)
	}
	if in["operation"] == "discover" {
		reply(map[string]any{
			"status":       "applicable",
			"custom_views": true,
			"view_schema": map[string]any{"type": "object", "additionalProperties": false,
				"properties": map[string]any{"tag": map[string]any{"type": "string"}}},
			"views": []map[string]any{
				{"id": "open", "title": "Open", "remote_search": true},
				{"id": "broken-url", "title": "Broken URL"},
				{"id": "stuck", "title": "Stuck"},
			},
		})
		return
	}
	items := []string{"1", "2", "2", "3", "4", "5"}
	start := 0
	if c, ok := in["cursor"].(string); ok {
		start, _ = strconv.Atoi(c)
	}
	end := min(start+int(in["limit"].(float64)), len(items))
	out := []map[string]any{}
	for _, id := range items[start:end] {
		url := "https://example.test/issues/" + id
		if in["view"] == "broken-url" {
			url = "file:///etc/passwd"
		}
		title := "Item " + id + "\x1b[31m"
		if s, _ := in["search"].(string); s == "" || strings.Contains(title, s) {
			out = append(out, map[string]any{"id": id, "title": title, "url": url})
		}
	}
	res := map[string]any{"status": "ok", "items": out}
	switch {
	case in["view"] == "stuck":
		res["next_cursor"] = "same"
	case end < len(items):
		res["next_cursor"] = strconv.Itoa(end)
	}
	reply(res)
}

func reply(v any) {
	if json.NewEncoder(os.Stdout).Encode(v) != nil {
		os.Exit(1)
	}
}
