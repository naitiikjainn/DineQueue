package queue

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type Arrival struct {
	Name string `json:"name"`
	Size int    `json:"size"`
}

func (a Arrival) valid(key string) bool {
	return a.Size > 0 && a.Size <= 12 && strings.TrimSpace(a.Name) != "" &&
		utf8.RuneCountInString(a.Name) <= 60 && strings.IndexFunc(a.Name, unicode.IsControl) < 0 &&
		len(key) <= 128 && strings.IndexFunc(key, unicode.IsControl) < 0
}

// Arrive returns the current party and whether a new visit was created.
// A retry with the same non-empty key cannot add another party.
func (s *Store) Arrive(ctx context.Context, a Arrival, key string) (Party, bool, error) {
	a.Name = strings.TrimSpace(a.Name)
	if !a.valid(key) {
		return Party{}, false, ErrInvalid
	}
	var party Party
	created := false
	err := s.change(ctx, func(tx pgx.Tx) error {
		if key != "" {
			prior, err := scanParty(tx.QueryRow(ctx, "SELECT "+fields+" FROM parties WHERE request_key=$1 AND room_id=$2", key, s.room))
			if err == nil {
				if prior.Name != a.Name || prior.Size != a.Size {
					return ErrKey
				}
				party = prior
				return nil
			}
			if !errors.Is(err, ErrMissing) {
				return err
			}
		}

		var err error
		party, err = s.insert(ctx, tx, a, key)
		created = err == nil
		return err
	})
	if err != nil {
		return Party{}, false, err
	}
	return party, created, nil
}

func (s *Store) insert(ctx context.Context, tx pgx.Tx, a Arrival, key string) (Party, error) {
	var fits bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM dining_tables WHERE seats >= $1)", a.Size).Scan(&fits); err != nil {
		return Party{}, err
	}
	if !fits {
		return Party{}, ErrTooLarge
	}

	// A suitable free table can never have a waiting candidate:
	// departures promote the earliest fitting party in the same transaction.
	var table *int
	err := tx.QueryRow(ctx, `SELECT t.id FROM dining_tables t
            WHERE t.seats >= $1 AND NOT EXISTS (
                SELECT FROM parties WHERE room_id=$2 AND status='seated' AND table_id=t.id
            ) ORDER BY t.seats, t.id LIMIT 1`, a.Size, s.room).Scan(&table)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Party{}, err
	}

	return scanParty(tx.QueryRow(ctx, `INSERT INTO parties
            (name,size,request_key,table_id,status,seated_at,room_id)
            VALUES ($1,$2,NULLIF($3,''),$4,
                CASE WHEN $4::integer IS NULL THEN 'waiting' ELSE 'seated' END,
                CASE WHEN $4::integer IS NOT NULL THEN clock_timestamp() END,$5)
            RETURNING `+fields, a.Name, a.Size, key, table, s.room))
}
