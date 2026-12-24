package adminstate

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/gustaborges/work/internal/backlogstate"
	"github.com/gustaborges/work/internal/workhome"
)

func TestBacklogImageIsAbsentUntilWrittenAndRollsBack(t *testing.T) {
	ctx, h := context.Background(), workhome.At(t.TempDir())
	if err := h.EnsureLayout(); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(ctx, h); err != nil {
		t.Fatal(err)
	}
	add := func(s *Session) error {
		s.Backlogs.Repositories["k"] = backlogstate.Record{Hidden: []backlogstate.ViewRef{{View: "v"}}}
		return nil
	}
	err := WithWriteOptions(ctx, h, "test", add, WriteOptions{Checkpoint: func(p string) error {
		if p == "json:backlogs" {
			return errors.New("fault")
		}
		return nil
	}})
	if err == nil {
		t.Fatal("the fault was swallowed")
	}
	if _, err := os.Stat(h.BacklogsFile()); !os.IsNotExist(err) {
		t.Fatalf("a rolled back write left the document: %v", err)
	}
	if err := WithWrite(ctx, h, "test", add); err != nil {
		t.Fatal(err)
	}
	s, err := Read(ctx, h)
	if err != nil || len(s.Backlogs.Repositories["k"].Hidden) != 1 {
		t.Fatalf("%+v %v", s, err)
	}
}
