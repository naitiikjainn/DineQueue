package queue

import (
	"errors"
	"testing"

	"github.com/naitiikjainn/DineQueue/internal/testdb"
)

func restaurant(t *testing.T) *Store {
	t.Helper()
	s, err := New(t.Context(), testdb.Pool(t))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func arrive(t *testing.T, s *Store, size int) Party {
	t.Helper()
	p, created, err := s.Arrive(t.Context(), Arrival{"Arun", size}, "")
	if err != nil || !created {
		t.Fatalf("arrive: %v, created=%v", err, created)
	}
	return p
}

func TestBestFitAndRetry(t *testing.T) {
	s := restaurant(t)
	ctx := t.Context()
	p, created, err := s.Arrive(ctx, Arrival{"  Neha  ", 3}, "abc")
	if err != nil || !created || p.Name != "Neha" || p.TableID == nil || *p.TableID != 3 {
		t.Fatalf("%+v %v", p, err)
	}
	again, created, err := s.Arrive(ctx, Arrival{"Neha", 3}, "abc")
	if err != nil || created || again.ID != p.ID {
		t.Fatal("duplicate arrival", err)
	}
	if _, _, err = s.Arrive(ctx, Arrival{"Neha", 2}, "abc"); !errors.Is(err, ErrKey) {
		t.Fatal(err)
	}
	if _, _, err = s.Arrive(ctx, Arrival{"Max", 9}, ""); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	if _, err = s.Get(ctx, 1000); !errors.Is(err, ErrMissing) {
		t.Fatal(err)
	}
}

func TestOldestFittingParty(t *testing.T) {
	s := restaurant(t)
	ctx := t.Context()
	big := arrive(t, s, 8)
	small := arrive(t, s, 2)
	for _, size := range []int{2, 4, 4, 6} {
		arrive(t, s, size)
	}
	first := arrive(t, s, 7)
	second := arrive(t, s, 2)
	third := arrive(t, s, 1)
	if _, err := s.Close(ctx, first.ID, "complete"); !errors.Is(err, ErrState) {
		t.Fatal(err)
	}
	if _, err := s.Close(ctx, small.ID, "cancel"); !errors.Is(err, ErrState) {
		t.Fatal(err)
	}
	out, err := s.Close(ctx, small.ID, "complete")
	if err != nil || out.Promoted == nil || out.Promoted.ID != second.ID {
		t.Fatalf("promotion: %+v %v", out, err)
	}
	b, err := s.Board(ctx)
	if err != nil || len(b.Waiting) != 2 || b.Waiting[0].ID != first.ID || b.Waiting[1].ID != third.ID {
		t.Fatalf("board: %+v %v", b, err)
	}
	out, err = s.Close(ctx, big.ID, "complete")
	if err != nil || out.Promoted == nil || out.Promoted.ID != first.ID {
		t.Fatal("lost queue position", err)
	}
	if _, err = s.Close(ctx, big.ID, "complete"); !errors.Is(err, ErrState) {
		t.Fatal(err)
	}
	if _, err = s.Close(ctx, third.ID, "cancel"); err != nil {
		t.Fatal(err)
	}
	p, err := s.Get(ctx, third.ID)
	if err != nil || p.Status != "cancelled" || p.ClosedAt == nil {
		t.Fatal(p, err)
	}
}

func TestRestartKeepsVisits(t *testing.T) {
	s := restaurant(t)
	p := arrive(t, s, 6)
	again, err := New(t.Context(), s.db)
	if err != nil {
		t.Fatal(err)
	}
	b, err := again.Board(t.Context())
	if err != nil || len(b.Tables) != 6 || b.Tables[4].Party == nil || b.Tables[4].Party.ID != p.ID {
		t.Fatal(b, err)
	}
}
