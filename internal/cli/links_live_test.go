package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/gustaborges/work/internal/browser"
	"github.com/gustaborges/work/internal/linkrefresh"
	"github.com/gustaborges/work/internal/work"
)

func TestColumnCarriesTheLinkAddress(t *testing.T) {
	const key, value = "scm.pull_request", "https://github.com/o/r/pull/1"
	for name, row := range map[string]linkRow{
		"described":   {links: map[string]linkrefresh.State{key: {Value: value, Details: work.LinkDetails{Label: "#1"}}}},
		"undescribed": {links: map[string]linkrefresh.State{key: {Value: value}}},
		"pending":     {links: map[string]linkrefresh.State{key: {Value: value}}, pending: map[string]bool{key: true}},
	} {
		if got := row.column([]string{key}); got.URL != value {
			t.Errorf("%s: column = %+v", name, got)
		}
	}
}

func TestOpenNotice(t *testing.T) {
	if got := openNotice("https://a.test", nil); got != "" {
		t.Error(got)
	}
	if got := openNotice("das\x1bdas", browser.ErrNotWebAddress); got != `not a web address: das\u001bdas` {
		t.Error(got)
	}
	if got := openNotice("https://a.test", errors.New("boom")); !strings.HasSuffix(got, "\nhttps://a.test") {
		t.Error(got)
	}
}
