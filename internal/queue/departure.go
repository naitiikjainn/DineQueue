package queue

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

type Departure struct {
	Party    Party  `json:"party"`
	Promoted *Party `json:"promoted,omitempty"`
}

// Close cancels a wait or completes a seated visit. The caller must choose
// explicitly so an outdated cancel button cannot release an occupied table.
func (s *Store) Close(ctx context.Context, id int64, action string) (Departure, error) {
	var out Departure
	err := s.change(ctx, func(tx pgx.Tx) error {
		p, err := scanParty(tx.QueryRow(ctx, "SELECT "+fields+" FROM parties WHERE id=$1 AND room_id=$2", id, s.room))
		if err != nil {
			return err
		}

		var status string
		switch {
		case action == "cancel" && p.Status == "waiting":
			status = "cancelled"
		case action == "complete" && p.Status == "seated":
			status = "completed"
		default:
			return ErrState
		}

		out.Party, err = scanParty(tx.QueryRow(ctx, `UPDATE parties SET status=$1,closed_at=clock_timestamp()
            WHERE id=$2 AND room_id=$3 RETURNING `+fields, status, id, s.room))
		if err != nil || p.TableID == nil {
			return err
		}

		// Skip parties too large for this table without changing their order.
		next, err := scanParty(tx.QueryRow(ctx, `UPDATE parties
            SET status='seated', table_id=$1, seated_at=clock_timestamp()
            WHERE room_id=$2 AND id=(
                SELECT id FROM parties WHERE room_id=$2 AND status='waiting'
                AND size <= (SELECT seats FROM dining_tables WHERE id=$1)
                ORDER BY id LIMIT 1
            ) RETURNING `+fields, *p.TableID, s.room))
		if errors.Is(err, ErrMissing) {
			return nil
		}
		if err != nil {
			return err
		}
		out.Promoted = &next
		return nil
	})
	if err != nil {
		return Departure{}, err
	}
	return out, nil
}
