package link

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var _ Store = (*Postgres)(nil)

// Postgres is a Neon/Postgres-backed Store on top of a pgxpool.Pool.
type Postgres struct {
	pool *pgxpool.Pool
}

// NewPostgres wraps an existing pool. The caller owns (and closes) the pool —
// it's shared with the auth store.
func NewPostgres(pool *pgxpool.Pool) *Postgres { return &Postgres{pool: pool} }

// Open opens a pgx pool from a DSN. The caller must Close it.
func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

func (s *Postgres) CreateLink(ctx context.Context, ownerID, slug, target string) (*Link, error) {
	row := s.pool.QueryRow(ctx, `
		INSERT INTO links (owner_id, slug, target)
		VALUES ($1, $2, $3)
		RETURNING id, owner_id, slug, target, created_at
	`, ownerID, slug, target)
	l, err := scanLink(row)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrSlugTaken
		}
		return nil, err
	}
	return l, nil
}

func (s *Postgres) LinkBySlug(ctx context.Context, slug string) (*Link, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, owner_id, slug, target, created_at
		  FROM links WHERE slug = $1
	`, slug)
	l, err := scanLink(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return l, nil
}

func (s *Postgres) ListByOwner(ctx context.Context, ownerID string) ([]*Link, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, owner_id, slug, target, created_at
		  FROM links WHERE owner_id = $1
		 ORDER BY created_at DESC
	`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*Link, 0)
	for rows.Next() {
		l, err := scanLink(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Postgres) RecordClick(ctx context.Context, c Click) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO click_events (link_id, ts, referrer)
		VALUES ($1, $2, NULLIF($3, ''))
	`, c.LinkID, c.TS, c.Referrer)
	return err
}

func scanLink(row pgx.Row) (*Link, error) {
	var l Link
	if err := row.Scan(&l.ID, &l.OwnerID, &l.Slug, &l.Target, &l.CreatedAt); err != nil {
		return nil, err
	}
	return &l, nil
}

// isUniqueViolation reports whether err is a Postgres unique-constraint failure
// (SQLSTATE 23505) without importing pgconn at this boundary.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	type sqlState interface{ SQLState() string }
	var s sqlState
	if errors.As(err, &s) {
		return s.SQLState() == "23505"
	}
	return false
}
