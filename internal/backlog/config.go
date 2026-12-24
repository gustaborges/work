package backlog

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"

	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/backlogstate"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/workhome"
)

// Invalid reports a rejected setting.
func Invalid(format string, args ...any) error {
	return diag.Newf(diag.BacklogConfigInvalid, format, args...)
}

func ownerPresent(reg *registry.Registry, o backlogstate.Owner) bool {
	for _, c := range reg.Effective().ByRole(registry.RoleBacklogProvider) {
		if ownerOf(reg, c) == o {
			return true
		}
	}
	return false
}

func equalRecords(a, b backlogstate.Record) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

// Apply publishes change on the repository record the service read. It fails
// without writing when that record changed meanwhile, or when an owner the
// change relies on is no longer the registered one. Other repositories' records
// are preserved. A record left empty is removed.
func (s *Service) Apply(ctx context.Context, operation string, owners []backlogstate.Owner, change func(*backlogstate.Record) error) error {
	return adminstate.WithWrite(ctx, s.Home, operation, func(tx *adminstate.Session) error {
		rec := tx.Backlogs.Repositories[s.Repo.Key]
		if !equalRecords(rec, s.Record) {
			return diag.New(diag.AdministrationConflict, "the repository's backlog settings changed; retry the command")
		}
		for _, o := range owners {
			if !ownerPresent(tx.Registry, o) {
				return diag.New(diag.AdministrationConflict, "the provider changed or is unavailable; retry the command")
			}
		}
		if err := change(&rec); err != nil {
			return err
		}
		if equalRecords(rec, backlogstate.Record{}) {
			delete(tx.Backlogs.Repositories, s.Repo.Key)
		} else {
			tx.Backlogs.Repositories[s.Repo.Key] = rec
		}
		return nil
	})
}

// Reset removes the repository's settings and preferences, dormant ones
// included.
func (s *Service) Reset(ctx context.Context) error {
	return s.Apply(ctx, "work repository backlog reset", nil, func(r *backlogstate.Record) error {
		*r = backlogstate.Record{}
		return nil
	})
}

// Remember records ref as the last-used view, touching nothing else.
func Remember(ctx context.Context, h workhome.Home, repo Repository, ref backlogstate.ViewRef) error {
	return adminstate.WithWrite(ctx, h, "work backlog", func(tx *adminstate.Session) error {
		if !ownerPresent(tx.Registry, ref.Owner) {
			return diag.New(diag.AdministrationConflict, "the provider changed or is unavailable; retry the command")
		}
		rec := tx.Backlogs.Repositories[repo.Key]
		rec.LastUsed = &ref
		tx.Backlogs.Repositories[repo.Key] = rec
		return nil
	})
}

// Upsert replaces the element matched by same, or appends v.
func Upsert[T any](list []T, v T, same func(T) bool) []T {
	if i := slices.IndexFunc(list, same); i >= 0 {
		list[i] = v
		return list
	}
	return append(list, v)
}
