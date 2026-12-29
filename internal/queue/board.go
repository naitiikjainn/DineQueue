package queue

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type Table struct {
	ID    int    `json:"id"`
	Seats int    `json:"seats"`
	Party *Party `json:"party"`
}

type Board struct {
	Tables  []Table `json:"tables"`
	Waiting []Party `json:"waiting"`
}

// Board reads the floor and waitlist from the same snapshot. A promotion
// cannot leave a party visible in both lists during a refresh.
func (s *Store) Board(ctx context.Context) (Board, error) {
	b := Board{Tables: []Table{}, Waiting: []Party{}}
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.db, opts, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT id,seats FROM dining_tables ORDER BY id")
		if err != nil {
			return err
		}
		defer rows.Close()
		indices := map[int]int{}
		for rows.Next() {
			var t Table
			if err := rows.Scan(&t.ID, &t.Seats); err != nil {
				return err
			}
			indices[t.ID] = len(b.Tables)
			b.Tables = append(b.Tables, t)
		}
		if err := rows.Err(); err != nil {
			return err
		}

		active, err := tx.Query(ctx, "SELECT "+fields+" FROM parties WHERE room_id=$1 AND status IN ('waiting','seated') ORDER BY id", s.room)
		if err != nil {
			return err
		}
		defer active.Close()
		for active.Next() {
			p, err := scanParty(active)
			if err != nil {
				return err
			}
			if p.TableID == nil {
				b.Waiting = append(b.Waiting, p)
			} else {
				b.Tables[indices[*p.TableID]].Party = &p
			}
		}
		return active.Err()
	})
	return b, err
}
