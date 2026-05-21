package link

import (
	"context"
	"errors"
	"testing"
)

func TestMemoryCreateAndResolve(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()

	l, err := m.CreateLink(ctx, "usr_1", "abc", "https://example.com")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if l.Slug != "abc" || l.ID == "" || l.OwnerID != "usr_1" {
		t.Fatalf("unexpected link: %+v", l)
	}

	got, err := m.LinkBySlug(ctx, "abc")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got.Target != "https://example.com" {
		t.Fatalf("target = %q, want https://example.com", got.Target)
	}
}

func TestMemoryDuplicateSlug(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	if _, err := m.CreateLink(ctx, "usr_1", "dup", "https://a.com"); err != nil {
		t.Fatal(err)
	}
	_, err := m.CreateLink(ctx, "usr_2", "dup", "https://b.com")
	if !errors.Is(err, ErrSlugTaken) {
		t.Fatalf("err = %v, want ErrSlugTaken", err)
	}
}

func TestMemoryNotFound(t *testing.T) {
	_, err := NewMemory().LinkBySlug(context.Background(), "missing")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestMemoryListByOwner(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	for _, tc := range []struct{ owner, slug, target string }{
		{"usr_1", "a", "https://a.com"},
		{"usr_1", "b", "https://b.com"},
		{"usr_2", "c", "https://c.com"},
	} {
		if _, err := m.CreateLink(ctx, tc.owner, tc.slug, tc.target); err != nil {
			t.Fatalf("create %s: %v", tc.slug, err)
		}
	}

	one, err := m.ListByOwner(ctx, "usr_1")
	if err != nil {
		t.Fatal(err)
	}
	if len(one) != 2 {
		t.Fatalf("usr_1 links = %d, want 2", len(one))
	}
	if two, _ := m.ListByOwner(ctx, "usr_2"); len(two) != 1 {
		t.Fatalf("usr_2 links = %d, want 1", len(two))
	}
	if none, _ := m.ListByOwner(ctx, "ghost"); len(none) != 0 {
		t.Fatalf("ghost links = %d, want 0", len(none))
	}
}

func TestMemoryRecordClick(t *testing.T) {
	m := NewMemory()
	if err := m.RecordClick(context.Background(), Click{LinkID: "1"}); err != nil {
		t.Fatalf("record: %v", err)
	}
	if m.ClickCount() != 1 {
		t.Fatalf("ClickCount = %d, want 1", m.ClickCount())
	}
}
