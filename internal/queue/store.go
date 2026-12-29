// Package queue owns the seating rules for a single restaurant.
package queue

import (
	"context"
	_ "embed"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schema string

var (
	ErrInvalid  = errors.New("invalid party name, size or request key")
	ErrTooLarge = errors.New("no table can seat this party")
	ErrMissing  = errors.New("party not found")
	ErrState    = errors.New("action not allowed for this party status")
	ErrKey      = errors.New("request key already used for another party")
)

type Party struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Size      int        `json:"size"`
	Status    string     `json:"status"`
	TableID   *int       `json:"table_id"`
	ArrivedAt time.Time  `json:"arrived_at"`
	SeatedAt  *time.Time `json:"seated_at,omitempty"`
	ClosedAt  *time.Time `json:"closed_at,omitempty"`
}

type Store struct {
	db   *pgxpool.Pool
	room int
}

func New(ctx context.Context, db *pgxpool.Pool) (*Store, error) {
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// Serialize bootstrap when two application processes start together.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(713142)"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, schema)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &Store{db: db, room: 1}, nil
}

func (s *Store) Ping(ctx context.Context) error { return s.db.Ping(ctx) }

// Serializing writers per room preserves arrival order even across API replicas.
// Reads do not acquire this lock.
func (s *Store) change(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var room int
		if err := tx.QueryRow(ctx, "SELECT id FROM rooms WHERE id=$1 AND (expires_at IS NULL OR expires_at>now()) FOR UPDATE", s.room).Scan(&room); err != nil {
			return err
		}
		return fn(tx)
	})
}

const fields = "id,name,size,status,table_id,arrived_at,seated_at,closed_at"

func scanParty(row pgx.Row) (Party, error) {
	var p Party
	err := row.Scan(&p.ID, &p.Name, &p.Size, &p.Status, &p.TableID, &p.ArrivedAt, &p.SeatedAt, &p.ClosedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Party{}, ErrMissing
	}
	return p, err
}

func (s *Store) Get(ctx context.Context, id int64) (Party, error) {
	return scanParty(s.db.QueryRow(ctx, "SELECT "+fields+" FROM parties WHERE id=$1 AND room_id=$2", id, s.room))
}
