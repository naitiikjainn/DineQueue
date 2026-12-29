package queue

import (
	"errors"
	"testing"
)

func TestPrivateRooms(t *testing.T) {
	ctx := t.Context()
	s := restaurant(t)
	local := arrive(t, s, 2)
	a, key, _, err := s.Demo(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	b, _, _, err := s.Demo(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	pa, _, err := a.Arrive(ctx, Arrival{"Ana", 2}, "abc")
	if err != nil {
		t.Fatal(err)
	}
	pb, _, err := b.Arrive(ctx, Arrival{"Ben", 2}, "abc")
	if err != nil || *pa.TableID != *pb.TableID || pa.ID == pb.ID {
		t.Fatal(err, pa, pb)
	}
	if _, err := a.Get(ctx, pb.ID); !errors.Is(err, ErrMissing) {
		t.Fatal(err)
	}
	if _, err := b.Close(ctx, pa.ID, "complete"); !errors.Is(err, ErrMissing) {
		t.Fatal(err)
	}
	if err := a.Reset(ctx, true); err != nil {
		t.Fatal(err)
	}
	board, err := a.Board(ctx)
	if err != nil || len(board.Waiting) != 2 {
		t.Fatal(err, board)
	}
	if err := b.Reset(ctx, false); err != nil {
		t.Fatal(err)
	}
	if err := s.Reset(ctx, true); !errors.Is(err, ErrState) {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(ctx, "UPDATE rooms SET expires_at=now() WHERE id=$1", a.room); err != nil {
		t.Fatal(err)
	}
	fresh, newKey, _, err := s.Demo(ctx, key)
	if err != nil || key == newKey || fresh.room == a.room {
		t.Fatal(err)
	}
	if err := s.Purge(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.db.QueryRow(ctx, "SELECT count(*) FROM parties WHERE room_id=$1", a.room).Scan(&count); err != nil || count != 0 {
		t.Fatal(err, count)
	}
	if _, err := s.Get(ctx, local.ID); err != nil {
		t.Fatal(err)
	}
}
