package backlog

import (
	"encoding/json"
	"slices"

	"github.com/gustaborges/work/internal/backlogstate"
)

// View is an effective view of one provider after repository settings.
type View struct {
	Ref          backlogstate.ViewRef
	Title        string
	Config       json.RawMessage
	RemoteSearch bool
	Custom       bool
	Hidden       bool
	// Invalid says why the view cannot be opened; empty when it can.
	Invalid  string
	Provider *Provider
}

// ID is the command-line spelling, plugin@marketplace/component/view.
func (v View) ID() string { return v.Ref.Component + "/" + v.Ref.View }

// Available reports whether the view can be browsed.
func (v View) Available() bool { return !v.Hidden && v.Invalid == "" }

// EffectiveViews overlays the repository record on the discovered presets, adds
// custom views and orders them: stored order first, then discovery order, with
// each provider's views kept together.
func EffectiveViews(providers []Provider, rec backlogstate.Record) []View {
	var views []View
	for i := range providers {
		p := &providers[i]
		if len(p.Response.Views) == 0 && (!p.Response.CustomViews || p.Status != "applicable") {
			continue
		}
		add := func(v View, layers ...json.RawMessage) {
			v.Provider = p
			config, err := p.ViewSchema.Apply(layers...)
			if err != nil {
				v.Invalid = "The view configuration no longer matches the provider: " + safe(err.Error())
			}
			v.Config = config
			v.Hidden = slices.Contains(rec.Hidden, v.Ref)
			views = append(views, v)
		}
		for _, d := range p.Response.Views {
			v := View{Ref: backlogstate.ViewRef{Owner: p.Owner, View: d.ID}, Title: d.Title, RemoteSearch: d.RemoteSearch}
			layers := []json.RawMessage{d.Config}
			for _, o := range rec.Overrides {
				if o.ViewRef == v.Ref {
					if o.Title != "" {
						v.Title = safe(o.Title)
					}
					layers = append(layers, o.Config)
				}
			}
			add(v, layers...)
		}
		if !p.Response.CustomViews {
			continue
		}
		for _, c := range rec.Custom {
			if c.Owner == p.Owner {
				add(View{Ref: c.ViewRef, Title: safe(c.Title), RemoteSearch: p.Response.CustomRemoteSearch, Custom: true}, c.Config)
			}
		}
	}
	rank := func(v View) int {
		if i := slices.Index(rec.Order, v.Ref); i >= 0 {
			return i
		}
		return len(rec.Order)
	}
	slices.SortStableFunc(views, func(a, b View) int { return rank(a) - rank(b) })
	group := map[backlogstate.Owner]int{}
	for i, v := range views {
		if _, ok := group[v.Ref.Owner]; !ok {
			group[v.Ref.Owner] = i
		}
	}
	slices.SortStableFunc(views, func(a, b View) int { return group[a.Ref.Owner] - group[b.Ref.Owner] })
	return views
}

// Initial is the view to open without asking: the eligible last-used view, then
// the preferred one, then the only one. -1 means the user has to pick.
func Initial(views []View, rec backlogstate.Record) int {
	for _, ref := range []*backlogstate.ViewRef{rec.LastUsed, rec.Preferred} {
		if ref == nil {
			continue
		}
		if i := slices.IndexFunc(views, func(v View) bool { return v.Ref == *ref }); i >= 0 {
			return i
		}
	}
	if len(views) == 1 {
		return 0
	}
	return -1
}

// Visible filters to the views that can be browsed.
func Visible(views []View) []View {
	var out []View
	for _, v := range views {
		if v.Available() {
			out = append(out, v)
		}
	}
	return out
}
