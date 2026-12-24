package backlog

import "testing"

func TestSanitizeURLNeverPassesASecretOn(t *testing.T) {
	for raw, want := range map[string]string{
		"https://user:secret@example.test/r.git?t=1": "https://example.test/r.git",
		"ssh://git:secret@example.test/r.git":        "ssh://git@example.test/r.git",
		"git@example.test:o/r.git":                   "git@example.test:o/r.git",
		"file:///srv/git/r.git":                      "file:///srv/git/r.git",
		"https://user:p%zz@example.test/r.git":       "",
		"https://user:p w@example.test/r.git":        "",
		"https://user:12#secret@example.test/r.git":  "",
		"hg::https://user:secret@example.test/r.git": "",
	} {
		if got := sanitizeURL(raw); got != want {
			t.Errorf("sanitizeURL(%q) = %q, want %q", raw, got, want)
		}
	}
}
