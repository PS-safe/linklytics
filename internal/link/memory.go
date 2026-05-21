package link

import (
	"context"
	"sort"
	"strconv"
	"sync"
	"time"
)

// Memory satisfies Store in-process for local dev and tests. Volatile: data is
// lost on restart. The Neon-backed Postgres store replaces it at the deploy step.
var _ Store = (*Memory)(nil)

// Memory is an in-process Store guarded by a single RWMutex.
type Memory struct {
	mu     sync.RWMutex
	bySlug map[string]*Link
	clicks []Click
	nextID int64
}

// NewMemory returns an empty in-memory store.
func NewMemory() *Memory {
	return &Memory{bySlug: make(map[string]*Link)}
}

func (m *Memory) CreateLink(_ context.Context, ownerID, slug, target string) (*Link, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.bySlug[slug]; ok {
		return nil, ErrSlugTaken
	}
	m.nextID++
	l := &Link{
		ID:        strconv.FormatInt(m.nextID, 10),
		OwnerID:   ownerID,
		Slug:      slug,
		Target:    target,
		CreatedAt: time.Now().UTC(),
	}
	m.bySlug[slug] = l
	cp := *l // hand the caller a value it owns, not map-owned state
	return &cp, nil
}

func (m *Memory) LinkBySlug(_ context.Context, slug string) (*Link, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	l, ok := m.bySlug[slug]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *l        // copy: callers must not alias map-owned state (a future update
	return &cp, nil // path would otherwise race the redirect read).
}

func (m *Memory) ListByOwner(_ context.Context, ownerID string) ([]*Link, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*Link, 0)
	for _, l := range m.bySlug {
		if l.OwnerID == ownerID {
			cp := *l
			out = append(out, &cp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (m *Memory) RecordClick(_ context.Context, c Click) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clicks = append(m.clicks, c)
	return nil
}

// ClickCount returns the number of recorded clicks. Test/observability helper.
func (m *Memory) ClickCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.clicks)
}
