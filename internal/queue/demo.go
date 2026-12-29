package queue

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const DemoLifetime = 30 * time.Minute

// Demo returns a scoped store. Only a digest of the browser's opaque token
// is persisted. Room 1 is reserved for the local, shared host desk.
func (s *Store) Demo(ctx context.Context, token string) (*Store, string, time.Time, error) {
	demo := &Store{db: s.db}
	var expires time.Time
	if token != "" {
		hash := sha256.Sum256([]byte(token))
		err := s.db.QueryRow(ctx, `SELECT id,expires_at FROM rooms
            WHERE token_hash=$1 AND expires_at>now()`, hash[:]).Scan(&demo.room, &expires)
		if err == nil {
			return demo, token, expires, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, "", expires, err
		}
	}
	token = rand.Text()
	hash := sha256.Sum256([]byte(token))
	err := s.db.QueryRow(ctx, `INSERT INTO rooms(id,token_hash,expires_at)
        VALUES(nextval('demo_ids'),$1,now()+$2*interval '1 second') RETURNING id,expires_at`,
		hash[:], int(DemoLifetime.Seconds())).Scan(&demo.room, &expires)
	return demo, token, expires, err
}

// Purge runs on demand so an idle app does not keep the database awake.
func (s *Store) Purge(ctx context.Context) error {
	_, err := s.db.Exec(ctx, `DELETE FROM rooms WHERE id<>1 AND expires_at<=now()`)
	return err
}

// Reset replaces only the calling visitor's visits, in one transaction.
// The same seating algorithm handles both sample and interactive arrivals.
func (s *Store) Reset(ctx context.Context, sample bool) error {
	if s.room <= 1 {
		return ErrState
	}
	return s.change(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "DELETE FROM parties WHERE room_id=$1", s.room); err != nil {
			return err
		}
		if sample {
			for _, a := range []Arrival{{"Aarav", 2}, {"Diya", 3}, {"Ishaan", 4}, {"Neha", 5}, {"Kabir", 7}, {"Sana", 6}, {"Aditya", 4}} {
				if _, err := s.insert(ctx, tx, a, ""); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
