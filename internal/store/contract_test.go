package store

import (
	"context"
	"os"
	"testing"

	"github.com/amirmohammad/findit/internal/catalog"
	"github.com/amirmohammad/findit/internal/embed"
)

// contract runs against Memory always and Postgres when FINDIT_TEST_DATABASE_URL is set
// (CI provides a pgvector service container; not runnable on the dev laptop without Docker).
var yes = true

func contract(t *testing.T, s Store) {
	ctx := context.Background()
	items := []catalog.Item{
		{ID: "a", Title: "Red wool sofa", Description: "comfy couch", Category: "furniture", PriceCents: 50000, InStock: true},
		{ID: "b", Title: "Blue desk lamp", Description: "led light", Category: "lighting", PriceCents: 2000, InStock: false},
		{ID: "c", Title: "Cold start kettle", Description: "no embedding", Category: "kitchen", PriceCents: 3000, InStock: true},
	}
	if err := s.UpsertItems(ctx, items); err != nil {
		t.Fatal(err)
	}
	for _, it := range items[:2] {
		v, _ := embed.Hash{}.Embed(ctx, it.Title+" "+it.Description)
		if err := s.SetEmbedding(ctx, it.ID, v); err != nil {
			t.Fatal(err)
		}
	}
	if v, err := s.Embedding(ctx, "c"); err != nil || v != nil {
		t.Fatalf("cold item must have nil embedding: %v %v", v, err)
	}
	h, err := s.Keyword(ctx, []string{"sofa"}, catalog.Filters{}, 10)
	if err != nil || len(h) != 1 || h[0].ID != "a" {
		t.Fatalf("keyword: %v %v", h, err)
	}
	if h, _ = s.Keyword(ctx, []string{"sofa", "lamp"}, catalog.Filters{InStock: &yes}, 10); len(h) != 1 || h[0].ID != "a" {
		t.Fatalf("stock filter / OR semantics: %v", h)
	}
	q, _ := embed.Hash{}.Embed(ctx, "blue lamp")
	if h, err = s.Vector(ctx, q, catalog.Filters{}, 10); err != nil || len(h) != 2 || h[0].ID != "b" {
		t.Fatalf("vector (cold item c must be skipped): %v %v", h, err)
	}
	if err := s.AddCoView(ctx, "a", "b"); err != nil {
		t.Fatal(err)
	}
	if h, _ = s.CoViewed(ctx, "b", 5); len(h) != 1 || h[0].ID != "a" {
		t.Fatalf("coview must be symmetric: %v", h)
	}
	if _, err := s.Get(ctx, []string{"a", "zzz"}); err != nil {
		t.Fatal(err)
	}
}

func TestMemoryContract(t *testing.T) { contract(t, NewMemory()) }

func TestPostgresContract(t *testing.T) {
	url := os.Getenv("FINDIT_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("FINDIT_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	p, err := NewPostgres(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	_, _ = p.pool.Exec(ctx, "TRUNCATE items, coview, item_stats")
	contract(t, p)
}
