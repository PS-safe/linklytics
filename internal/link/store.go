package link

import (
	"context"
	"errors"
)

// Sentinel errors returned by Store implementations.
var (
	ErrNotFound  = errors.New("link: not found")
	ErrSlugTaken = errors.New("link: slug already taken")
)

// Store is the persistence contract. Resolution (LinkBySlug) is deliberately
// separate from click recording (RecordClick): the redirect path resolves the
// target fast and records the click afterwards, off the hot path.
type Store interface {
	CreateLink(ctx context.Context, ownerID, slug, target string) (*Link, error)
	LinkBySlug(ctx context.Context, slug string) (*Link, error)
	ListByOwner(ctx context.Context, ownerID string) ([]*Link, error)
	RecordClick(ctx context.Context, c Click) error
}
